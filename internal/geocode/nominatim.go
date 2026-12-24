// Package geocode resolves a place name to coordinates using the public
// OpenStreetMap Nominatim API. It backs the optional "enrich" step of the
// indexer, which estimates the timezone of stations that carry neither a
// subdivision nor coordinates.
//
// Nominatim's usage policy requires a descriptive User-Agent and at most one
// request per second, both of which this client enforces.
package geocode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultBaseURL is the public Nominatim endpoint.
	DefaultBaseURL = "https://nominatim.openstreetmap.org"

	// DefaultMinInterval keeps us at or below one request per second.
	DefaultMinInterval = 1100 * time.Millisecond

	maxResponseBytes = 4 << 20
)

// ErrNotFound is returned when a query matches nothing.
var ErrNotFound = errors.New("geocode: place not found")

// Place is one geocoder hit.
type Place struct {
	DisplayName string
	Latitude    float64
	Longitude   float64
}

// Client is a minimal Nominatim search client.
type Client struct {
	BaseURL     string
	UserAgent   string
	HTTPClient  *http.Client
	MinInterval time.Duration
	// Sleep waits for the given duration; it is replaceable in tests.
	Sleep func(ctx context.Context, d time.Duration) error

	last time.Time
}

// New returns a Client for the public Nominatim endpoint.
func New(userAgent string) *Client {
	return &Client{
		BaseURL:     DefaultBaseURL,
		UserAgent:   userAgent,
		HTTPClient:  &http.Client{},
		MinInterval: DefaultMinInterval,
	}
}

// Search returns the best match for query, or ErrNotFound.
func (c *Client) Search(ctx context.Context, query string) (Place, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return Place{}, ErrNotFound
	}
	if err := c.wait(ctx); err != nil {
		return Place{}, err
	}

	q := url.Values{}
	q.Set("q", query)
	q.Set("format", "jsonv2")
	q.Set("limit", "1")
	q.Set("addressdetails", "0")

	base := c.BaseURL
	if base == "" {
		base = DefaultBaseURL
	}
	endpoint := strings.TrimRight(base, "/") + "/search?" + q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Place{}, err
	}
	req.Header.Set("User-Agent", c.UserAgent)
	req.Header.Set("Accept", "application/json")

	hc := c.HTTPClient
	if hc == nil {
		hc = &http.Client{}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return Place{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return Place{}, fmt.Errorf("geocode: unexpected status %s", resp.Status)
	}

	var results []struct {
		DisplayName string `json:"display_name"`
		Lat         string `json:"lat"`
		Lon         string `json:"lon"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&results); err != nil {
		return Place{}, fmt.Errorf("geocode: decode: %w", err)
	}
	if len(results) == 0 {
		return Place{}, ErrNotFound
	}

	lat, err := strconv.ParseFloat(results[0].Lat, 64)
	if err != nil {
		return Place{}, fmt.Errorf("geocode: bad latitude %q: %w", results[0].Lat, err)
	}
	lon, err := strconv.ParseFloat(results[0].Lon, 64)
	if err != nil {
		return Place{}, fmt.Errorf("geocode: bad longitude %q: %w", results[0].Lon, err)
	}
	return Place{
		DisplayName: results[0].DisplayName,
		Latitude:    lat,
		Longitude:   lon,
	}, nil
}

// wait enforces MinInterval between requests.
func (c *Client) wait(ctx context.Context) error {
	interval := c.MinInterval
	if interval <= 0 || c.last.IsZero() {
		c.last = time.Now()
		return nil
	}
	if d := interval - time.Since(c.last); d > 0 {
		sleep := c.Sleep
		if sleep == nil {
			sleep = func(ctx context.Context, d time.Duration) error {
				timer := time.NewTimer(d)
				defer timer.Stop()
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-timer.C:
					return nil
				}
			}
		}
		if err := sleep(ctx, d); err != nil {
			return err
		}
	}
	c.last = time.Now()
	return nil
}
