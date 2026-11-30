package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// latestRelease asks Docker Hub for the newest vX.Y.Z tag of the image self-hosters run.
// The answer is cached for 6 hours; failures are cached for 30 minutes so a server without
// internet access doesn't wait on every page load.
type releaseChecker struct {
	mu      sync.Mutex
	version string
	err     error
	at      time.Time
	url     string
	client  *http.Client
}

func newReleaseChecker() *releaseChecker {
	return &releaseChecker{
		url:    "https://hub.docker.com/v2/repositories/alexcao194/kairso/tags?page_size=50&ordering=last_updated",
		client: &http.Client{Timeout: 4 * time.Second},
	}
}

func (c *releaseChecker) latest(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ttl := 6 * time.Hour
	if c.err != nil {
		ttl = 30 * time.Minute
	}
	if !c.at.IsZero() && time.Since(c.at) < ttl {
		return c.version, c.err
	}
	c.version, c.err = c.fetch(ctx)
	c.at = time.Now()
	return c.version, c.err
}

func (c *releaseChecker) fetch(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return "", err
	}
	res, err := c.client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("docker hub: HTTP %d", res.StatusCode)
	}
	var body struct {
		Results []struct {
			Name string `json:"name"`
		} `json:"results"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		return "", err
	}
	best := ""
	for _, r := range body.Results {
		if parseSemver(r.Name) != nil && (best == "" || newerVersion(r.Name, best)) {
			best = r.Name
		}
	}
	return best, nil
}

// parseSemver reads "v1.2.3" (a leading v and a -suffix are allowed); nil if it isn't one.
func parseSemver(v string) []int {
	v = strings.TrimPrefix(v, "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		return nil // pre-releases are not offered as updates
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return nil
	}
	out := make([]int, 3)
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil
		}
		out[i] = n
	}
	return out
}

// newerVersion reports whether a is a higher version than b.
func newerVersion(a, b string) bool {
	pa, pb := parseSemver(a), parseSemver(b)
	if pa == nil {
		return false
	}
	if pb == nil {
		return true
	}
	for i := range 3 {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return false
}
