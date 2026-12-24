// Package probe checks whether a stream URL really answers with audio.
//
// It exists for station reports: a listener says "it plays but there is no
// audio", and the reporting pipeline probes the stream to see whether the
// server answers with audio at all. Silence inside a valid stream cannot be
// detected without decoding, so a successful probe never disproves a report.
package probe

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
	"time"
)

// Result is the outcome of probing one stream.
type Result string

const (
	// ResultOK means the server answered with something that looks like audio.
	ResultOK Result = "ok"
	// ResultNotAudio means the server answered, but not with audio (an HTML
	// error page, a playlist, an empty body, ...).
	ResultNotAudio Result = "not_audio"
	// ResultDead means the connection failed or the server returned an error
	// status.
	ResultDead Result = "dead"
	// ResultTimeout means the server did not answer in time.
	ResultTimeout Result = "timeout"
)

const (
	// DefaultTimeout bounds a single probe.
	DefaultTimeout = 10 * time.Second
	// DefaultUserAgent identifies this project to the stream server.
	DefaultUserAgent = "2amradio/0.1"
	// maxSampleBytes is how much of the stream we read before hanging up.
	maxSampleBytes = 32 << 10
	// sniffBytes is how much of the sample we scan for an audio signature.
	sniffBytes = 4 << 10
)

// Report is the outcome of a probe.
type Report struct {
	URL         string
	HTTPStatus  int
	ContentType string
	Result      Result
	Bytes       int
	Detail      string
	CheckedAt   time.Time
}

// OK reports whether the stream answered with audio.
func (r Report) OK() bool { return r.Result == ResultOK }

// Options configures Stream. The zero value is usable.
type Options struct {
	HTTPClient *http.Client
	UserAgent  string
	Timeout    time.Duration
	Now        func() time.Time
}

// Stream probes url and classifies the answer. It never downloads a whole
// stream: it reads at most 32 KiB and closes the connection.
func Stream(ctx context.Context, url string, opts Options) Report {
	userAgent := opts.UserAgent
	if userAgent == "" {
		userAgent = DefaultUserAgent
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{}
	}

	report := Report{URL: url, CheckedAt: now().UTC()}

	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, url, nil)
	if err != nil {
		report.Result = ResultDead
		report.Detail = err.Error()
		return report
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Icy-MetaData", "1")
	req.Header.Set("Accept", "*/*")

	resp, err := client.Do(req)
	if err != nil {
		report.Result = classifyError(err)
		report.Detail = err.Error()
		return report
	}
	defer resp.Body.Close()

	report.HTTPStatus = resp.StatusCode
	report.ContentType = normalizeContentType(resp.Header.Get("Content-Type"))

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
		report.Result = ResultDead
		report.Detail = fmt.Sprintf("unexpected status %d", resp.StatusCode)
		return report
	}

	sample, readErr := io.ReadAll(io.LimitReader(resp.Body, maxSampleBytes))
	report.Bytes = len(sample)
	if len(sample) == 0 && readErr != nil {
		report.Result = classifyError(readErr)
		report.Detail = readErr.Error()
		return report
	}

	report.Result, report.Detail = classify(report.ContentType, sample)
	return report
}

// classify decides what the response is, from its Content-Type and the bytes
// we read. Streams start mid-frame, so the signature is scanned for rather
// than expected at offset zero.
func classify(contentType string, sample []byte) (Result, string) {
	if len(sample) == 0 {
		return ResultNotAudio, "empty response body"
	}
	if looksLikeDocument(contentType, sample) {
		return ResultNotAudio, "server answered with a document instead of audio"
	}
	if isAudioContentType(contentType) {
		return ResultOK, ""
	}
	if kind := Sniff(sample); kind != "" {
		return ResultOK, "detected " + kind + " without an audio content type"
	}
	if contentType == "" {
		return ResultNotAudio, "no content type and no audio signature"
	}
	return ResultNotAudio, "content type " + contentType + " is not audio"
}

func normalizeContentType(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if mediaType, _, err := mime.ParseMediaType(value); err == nil {
		return strings.ToLower(mediaType)
	}
	return strings.ToLower(value)
}

func isAudioContentType(contentType string) bool {
	switch {
	case strings.HasPrefix(contentType, "audio/"):
		return true
	case contentType == "application/ogg", contentType == "application/opus":
		return true
	default:
		return false
	}
}

func looksLikeDocument(contentType string, sample []byte) bool {
	switch contentType {
	case "text/html", "application/xhtml+xml", "text/xml", "application/xml", "text/plain":
		return true
	}
	head := bytes.ToLower(bytes.TrimSpace(sample[:min(len(sample), 64)]))
	return bytes.HasPrefix(head, []byte("<!doctype")) || bytes.HasPrefix(head, []byte("<html"))
}

// Sniff looks for an audio signature within the first sniffBytes of sample and
// returns a human readable kind, or "" when nothing matches.
func Sniff(sample []byte) string {
	limit := min(len(sample), sniffBytes)
	sample = sample[:limit]

	if bytes.Contains(sample, []byte("OggS")) {
		return "ogg"
	}
	if bytes.Contains(sample, []byte("fLaC")) {
		return "flac"
	}
	if bytes.Contains(sample, []byte("ID3")) {
		return "mp3"
	}
	for i := 0; i+12 <= limit; i++ {
		if sample[i] == 'R' && sample[i+1] == 'I' && sample[i+2] == 'F' && sample[i+3] == 'F' &&
			sample[i+8] == 'W' && sample[i+9] == 'A' && sample[i+10] == 'V' && sample[i+11] == 'E' {
			return "wav"
		}
	}
	for i := 0; i+2 <= limit; i++ {
		if isMP3Sync(sample[i], sample[i+1]) {
			return "mp3"
		}
		if isADTSSync(sample[i], sample[i+1]) {
			return "aac"
		}
	}
	return ""
}

// isMP3Sync matches the 11-bit MPEG audio frame sync word plus valid layer and
// bitrate bits.
func isMP3Sync(b0, b1 byte) bool {
	if b0 != 0xFF || b1&0xE0 != 0xE0 {
		return false
	}
	// Layer bits 00 are reserved, so a 0x00 there is not a valid frame header.
	return b1&0x06 != 0x00
}

// isADTSSync matches the 12-bit ADTS sync word (0xFFF) used by AAC streams.
func isADTSSync(b0, b1 byte) bool {
	return b0 == 0xFF && b1&0xF6 == 0xF0
}

func classifyError(err error) Result {
	if errors.Is(err, context.DeadlineExceeded) {
		return ResultTimeout
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return ResultTimeout
	}
	return ResultDead
}
