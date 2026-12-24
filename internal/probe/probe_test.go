package probe

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Real first bytes captured from streams in the catalog. Two of them start
// mid-frame, which is why Sniff scans instead of checking offset zero.
var (
	mp3Frame     = []byte{0xff, 0xfb, 0x92, 0x44, 0xe7, 0x80, 0x03, 0x02}
	mp3MidFrame  = []byte{0xef, 0xf7, 0xe0, 0x41, 0x22, 0x8a, 0x04, 0x44}
	aacFrame     = []byte{0xff, 0xf1, 0x50, 0x80, 0x2b, 0x21, 0x30, 0x21}
	mp3Noise     = []byte{0xdc, 0xf9, 0x93, 0xf3, 0xbb, 0x64, 0xed, 0x3f}
	htmlDocument = []byte("<!DOCTYPE html><html><body>gone</body></html>")
)

func TestSniffRecognisesRealStreams(t *testing.T) {
	tests := []struct {
		name   string
		sample []byte
		want   string
	}{
		{"mp3 frame at offset 0", mp3Frame, "mp3"},
		{"aac adts frame", aacFrame, "aac"},
		{"mp3 after junk", append([]byte{0x00, 0x11, 0x22}, mp3Frame...), "mp3"},
		{"id3 header", []byte("ID3\x04\x00\x00\x00\x00\x00\x00"), "mp3"},
		{"ogg", []byte("OggS\x00\x02\x00\x00"), "ogg"},
		{"flac", []byte("fLaC\x00\x00\x00\x22"), "flac"},
		{"wav", []byte("RIFF\x24\x08\x00\x00WAVEfmt "), "wav"},
		{"html", htmlDocument, ""},
		{"plain text", []byte("the stream is gone"), ""},
		{"mid-frame mp3 is not a signature", mp3MidFrame, ""},
		{"noise", mp3Noise, ""},
		{"empty", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Sniff(tt.sample); got != tt.want {
				t.Errorf("Sniff = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestClassify(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		sample      []byte
		want        Result
	}{
		{"audio content type", "audio/mpeg", mp3Frame, ResultOK},
		{"aac content type", "audio/aac", aacFrame, ResultOK},
		{"ogg content type", "application/ogg", []byte("OggS\x00\x02"), ResultOK},
		{"sniffed without a content type", "", mp3Frame, ResultOK},
		{"sniffed as octet stream", "application/octet-stream", aacFrame, ResultOK},
		{"html error page", "text/html", htmlDocument, ResultNotAudio},
		{"html served as octet stream", "application/octet-stream", htmlDocument, ResultNotAudio},
		{"html without content type", "", htmlDocument, ResultNotAudio},
		{"empty body", "audio/mpeg", nil, ResultNotAudio},
		{"json", "application/json", []byte(`{"error":"nope"}`), ResultNotAudio},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, detail := classify(tt.contentType, tt.sample)
			if got != tt.want {
				t.Errorf("classify = %q (%s), want %q", got, detail, tt.want)
			}
		})
	}
}

func TestStreamAgainstServers(t *testing.T) {
	tests := []struct {
		name     string
		handler  http.HandlerFunc
		want     Result
		wantBody bool // whether Bytes should be > 0
	}{
		{
			name: "healthy mp3 stream",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "audio/mpeg")
				w.Write(mp3Frame)
				w.Write(make([]byte, 4096))
			},
			want:     ResultOK,
			wantBody: true,
		},
		{
			name: "200 with an html error page",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/html")
				fmt.Fprint(w, string(htmlDocument))
			},
			want:     ResultNotAudio,
			wantBody: true,
		},
		{
			name: "404",
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.NotFound(w, r)
			},
			want: ResultDead,
		},
		{
			name: "500",
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "boom", http.StatusInternalServerError)
			},
			want: ResultDead,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(tt.handler)
			defer srv.Close()

			report := Stream(context.Background(), srv.URL+"/stream", Options{Timeout: 2 * time.Second})
			if report.Result != tt.want {
				t.Errorf("Result = %q (%s), want %q", report.Result, report.Detail, tt.want)
			}
			if tt.wantBody && report.Bytes == 0 {
				t.Errorf("Bytes = 0, want a sample")
			}
			if report.URL != srv.URL+"/stream" {
				t.Errorf("URL = %q", report.URL)
			}
			if report.CheckedAt.IsZero() {
				t.Error("CheckedAt is zero")
			}
		})
	}
}

func TestStreamSendsExpectedHeaders(t *testing.T) {
	var gotUA, gotIcy string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		gotIcy = r.Header.Get("Icy-MetaData")
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Write(mp3Frame)
	}))
	defer srv.Close()

	Stream(context.Background(), srv.URL, Options{})
	if gotUA != DefaultUserAgent {
		t.Errorf("User-Agent = %q, want %q", gotUA, DefaultUserAgent)
	}
	if gotIcy != "1" {
		t.Errorf("Icy-MetaData = %q, want 1", gotIcy)
	}
}

func TestStreamReportsTimeout(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	defer func() {
		close(release)
		srv.Close()
	}()

	report := Stream(context.Background(), srv.URL, Options{Timeout: 50 * time.Millisecond})
	if report.Result != ResultTimeout {
		t.Errorf("Result = %q (%s), want %q", report.Result, report.Detail, ResultTimeout)
	}
}

func TestStreamReportsDeadConnection(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close() // nothing is listening any more

	report := Stream(context.Background(), url, Options{Timeout: time.Second})
	if report.Result != ResultDead {
		t.Errorf("Result = %q (%s), want %q", report.Result, report.Detail, ResultDead)
	}
}

func TestStreamCapsTheSample(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		chunk := make([]byte, 8192)
		copy(chunk, mp3Frame)
		for i := 0; i < 64; i++ {
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
	}))
	defer srv.Close()

	report := Stream(context.Background(), srv.URL, Options{Timeout: 3 * time.Second})
	if report.Result != ResultOK {
		t.Fatalf("Result = %q (%s), want ok", report.Result, report.Detail)
	}
	if report.Bytes > maxSampleBytes {
		t.Errorf("Bytes = %d, want at most %d", report.Bytes, maxSampleBytes)
	}
}
