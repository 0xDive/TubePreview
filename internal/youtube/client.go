package youtube

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

const maxBody = 12 << 20

var ErrCooldown = errors.New("upstream cooldown is active")

type Client struct {
	http         *http.Client
	mu           sync.Mutex
	blockedUntil map[string]time.Time
	nextRequest  map[string]time.Time
}

func NewClient() *Client {
	return &Client{
		http:         &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }},
		blockedUntil: make(map[string]time.Time),
		nextRequest:  make(map[string]time.Time),
	}
}

func imageHost(host string) bool {
	switch host {
	case "i.ytimg.com", "i1.ytimg.com", "i2.ytimg.com", "i3.ytimg.com", "i4.ytimg.com", "i9.ytimg.com", "img.youtube.com":
		return true
	}
	return false
}

func allowedURL(u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Opaque != "" || u.Fragment != "" {
		return false
	}
	if imageHost(u.Hostname()) {
		return true
	}
	switch u.Hostname() {
	case "www.youtube.com":
		return u.Path == "/watch" || u.Path == "/results" || channelPagePath.MatchString(u.EscapedPath())
	case "www.googleapis.com":
		return u.Path == "/youtube/v3/videos"
	}
	return false
}

type quickRequestsKey struct{}

// Apply the quick deadline to each network transfer, after the shared pacing delay.
func QuickRequests(ctx context.Context) context.Context {
	return context.WithValue(ctx, quickRequestsKey{}, true)
}

func (c *Client) Get(ctx context.Context, raw, locale string) ([]byte, int, error) {
	u, err := url.Parse(raw)
	if err != nil || !allowedURL(u) {
		return nil, 0, errors.New("upstream URL is not allowed")
	}
	host := u.Hostname()
	group := host
	interval := 350 * time.Millisecond
	if imageHost(host) {
		group = "youtube-image-cdn"
		interval = 200 * time.Millisecond
	}
	// Page and image requests use separate pacing clocks. All thumbnail hosts
	// share a single clock and cooldown, including across consecutive scans.
	c.mu.Lock()
	if time.Now().Before(c.blockedUntil[group]) {
		c.mu.Unlock()
		return nil, 0, ErrCooldown
	}
	start := time.Now()
	if next := c.nextRequest[group]; next.After(start) {
		start = next
	}
	c.nextRequest[group] = start.Add(interval)
	c.mu.Unlock()
	timer := time.NewTimer(time.Until(start))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return nil, 0, ctx.Err()
	case <-timer.C:
	}
	// An in-flight request may have established a cooldown while we waited.
	c.mu.Lock()
	cooling := time.Now().Before(c.blockedUntil[group])
	c.mu.Unlock()
	if cooling {
		return nil, 0, ErrCooldown
	}
	if quick, _ := ctx.Value(quickRequestsKey{}).(bool); quick {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, 0, errors.New("cannot construct upstream request")
	}
	req.Header.Set("User-Agent", "TubePreview/0.1 (+https://github.com/0xDive/TubePreview)")
	if locale != "" {
		req.Header.Set("Accept-Language", locale)
	}
	if imageHost(host) {
		req.Header.Set("Accept", "image/webp,image/jpeg,image/png,*/*;q=0.1")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		// Avoid echoing full request URLs: they may contain an API key.
		if ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		return nil, 0, errors.New("upstream request failed or timed out")
	}
	defer resp.Body.Close()
	if resp.StatusCode == 403 || resp.StatusCode == 429 {
		delay := time.Minute
		if s, e := strconv.Atoi(resp.Header.Get("Retry-After")); e == nil && s > 0 {
			delay = time.Duration(s) * time.Second
		}
		if t, e := http.ParseTime(resp.Header.Get("Retry-After")); e == nil && t.After(time.Now()) {
			delay = time.Until(t)
		}
		if delay < time.Minute {
			delay = time.Minute
		}
		c.mu.Lock()
		if until := time.Now().Add(delay); until.After(c.blockedUntil[group]) {
			c.blockedUntil[group] = until
		}
		c.mu.Unlock()
	}
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("upstream HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		if ctx.Err() != nil {
			return nil, resp.StatusCode, ctx.Err()
		}
		return nil, resp.StatusCode, errors.New("upstream response body could not be read")
	}
	if len(body) > maxBody {
		return nil, resp.StatusCode, errors.New("upstream response exceeds size limit")
	}
	return body, resp.StatusCode, nil
}
