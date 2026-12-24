package radiobrowser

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
	// DefaultUserAgent identifies this project to the Radio Browser API.
	DefaultUserAgent = "2amradio/0.1"

	// DiscoveryURL lists the mirrors that are currently reachable.
	DiscoveryURL = "https://all.api.radio-browser.info/json/servers"

	defaultPageSize          = 500
	defaultPerRequestTimeout = 10 * time.Second

	// maxBodyBytes bounds a single API response so a misbehaving mirror cannot
	// exhaust memory.
	maxBodyBytes = 64 << 20

	// maxPages stops pagination even if a mirror keeps returning full pages,
	// which would otherwise loop forever when Limit is 0.
	maxPages = 500
)

// DefaultBaseURLs is the static mirror list used when discovery is disabled or
// fails. Mirrors are tried in order and the first one that answers is reused.
var DefaultBaseURLs = []string{
	"https://de1.api.radio-browser.info",
	"https://fi1.api.radio-browser.info",
}

// Options configures a Client. All fields are optional.
type Options struct {
	BaseURLs          []string
	UserAgent         string
	HTTPClient        *http.Client
	PageSize          int
	Limit             int // 0 means "no client-side cap"
	PerRequestTimeout time.Duration
	Logf              func(format string, args ...any)
}

// Client is a minimal Radio Browser API client with mirror fallback.
type Client struct {
	baseURLs          []string
	userAgent         string
	http              *http.Client
	pageSize          int
	limit             int
	perRequestTimeout time.Duration
	logf              func(format string, args ...any)

	workingBase string
}

// New returns a Client with sane defaults filled in.
func New(opts Options) *Client {
	c := &Client{
		baseURLs:          opts.BaseURLs,
		userAgent:         opts.UserAgent,
		http:              opts.HTTPClient,
		pageSize:          opts.PageSize,
		limit:             opts.Limit,
		perRequestTimeout: opts.PerRequestTimeout,
		logf:              opts.Logf,
	}
	if len(c.baseURLs) == 0 {
		c.baseURLs = DefaultBaseURLs
	}
	if c.userAgent == "" {
		c.userAgent = DefaultUserAgent
	}
	if c.http == nil {
		c.http = &http.Client{}
	}
	if c.pageSize <= 0 {
		c.pageSize = defaultPageSize
	}
	if c.perRequestTimeout <= 0 {
		c.perRequestTimeout = defaultPerRequestTimeout
	}
	return c
}

func (c *Client) log(format string, args ...any) {
	if c.logf != nil {
		c.logf(format, args...)
	}
}

// bases returns the mirror list with the last known working mirror first.
func (c *Client) bases() []string {
	if c.workingBase == "" {
		return c.baseURLs
	}
	out := make([]string, 0, len(c.baseURLs))
	out = append(out, c.workingBase)
	for _, b := range c.baseURLs {
		if b != c.workingBase {
			out = append(out, b)
		}
	}
	return out
}

// FetchStations downloads up to Limit healthy HTTPS stations, paging through
// the search endpoint. It returns the stations and the mirror that served them.
// When a later page fails, the pages fetched so far are returned along with a
// log line instead of an error.
func (c *Client) FetchStations(ctx context.Context) ([]Station, string, error) {
	var all []Station
	seen := make(map[string]bool, c.pageSize)
	base := ""

	for offset := 0; ; {
		if offset/c.pageSize >= maxPages {
			c.log("radiobrowser: stopping after %d pages at offset %d", maxPages, offset)
			break
		}
		want := c.pageSize
		if c.limit > 0 {
			remaining := c.limit - offset
			if remaining <= 0 {
				break
			}
			want = min(want, remaining)
		}

		page, usedBase, err := c.fetchPage(ctx, offset, want)
		if err != nil {
			if len(all) == 0 {
				return nil, "", err
			}
			c.log("radiobrowser: page at offset %d failed, keeping %d stations: %v", offset, len(all), err)
			break
		}
		base = usedBase
		for _, s := range page {
			if s.UUID != "" && seen[s.UUID] {
				continue
			}
			seen[s.UUID] = true
			all = append(all, s)
		}
		offset += len(page)
		if len(page) < want {
			break
		}
	}
	return all, base, nil
}

func (c *Client) fetchPage(ctx context.Context, offset, limit int) ([]Station, string, error) {
	q := url.Values{}
	q.Set("hidebroken", "true")
	q.Set("lastcheckok", "1")
	q.Set("is_https", "true")
	q.Set("order", "clickcount")
	q.Set("reverse", "true")
	q.Set("limit", strconv.Itoa(limit))
	q.Set("offset", strconv.Itoa(offset))
	path := "/json/stations/search?" + q.Encode()

	bases := c.bases()
	errs := make([]error, 0, len(bases))
	for _, base := range bases {
		body, err := c.get(ctx, base, path)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", base, err))
			continue
		}
		var stations []Station
		if err := json.Unmarshal(body, &stations); err != nil {
			errs = append(errs, fmt.Errorf("%s: decode: %w", base, err))
			continue
		}
		if base != c.workingBase {
			c.log("radiobrowser: using mirror %s", base)
			c.workingBase = base
		}
		return stations, base, nil
	}
	return nil, "", fmt.Errorf("all %d mirrors failed: %w", len(bases), errors.Join(errs...))
}

func (c *Client) get(ctx context.Context, base, path string) ([]byte, error) {
	reqCtx, cancel := context.WithTimeout(ctx, c.perRequestTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, strings.TrimRight(base, "/")+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("unexpected status %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return nil, err
	}
	return body, nil
}

// Discover returns mirror base URLs published by the API's server list. The
// result is deduplicated by host name and keeps the API's ordering.
func Discover(ctx context.Context, hc *http.Client, userAgent string) ([]string, error) {
	if hc == nil {
		hc = &http.Client{}
	}
	if userAgent == "" {
		userAgent = DefaultUserAgent
	}
	reqCtx, cancel := context.WithTimeout(ctx, defaultPerRequestTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, DiscoveryURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("discovery: unexpected status %s", resp.Status)
	}

	var servers []Server
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&servers); err != nil {
		return nil, fmt.Errorf("discovery: decode: %w", err)
	}

	seen := make(map[string]bool, len(servers))
	out := make([]string, 0, len(servers))
	for _, s := range servers {
		name := strings.ToLower(strings.TrimSpace(s.Name))
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, "https://"+name)
	}
	if len(out) == 0 {
		return nil, errors.New("discovery: no mirrors returned")
	}
	return out, nil
}
