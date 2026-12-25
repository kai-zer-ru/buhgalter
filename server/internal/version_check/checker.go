package version_check

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultRepo      = "kai-zer-ru/buhgalter"
	defaultCacheTTL  = 24 * time.Hour
	githubUserAgent  = "buhgalter-version-check"
	githubAPIBaseURL = "https://api.github.com/repos/"
)

type Checker struct {
	currentVersion string
	repo           string
	CacheTTL       time.Duration
	httpClient     *http.Client

	mu    sync.Mutex
	cache CachedRelease
}

type CachedRelease struct {
	FetchedAt time.Time
	TagName   string
	HtmlURL   string
}

type githubRelease struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
}

type Result struct {
	CurrentVersion  string `json:"current_version"`
	LatestVersion   string `json:"latest_version,omitempty"`
	UpdateAvailable bool   `json:"update_available"`
	ReleaseURL      string `json:"release_url,omitempty"`
}

func NewChecker(currentVersion string) *Checker {
	return &Checker{
		currentVersion: strings.TrimSpace(currentVersion),
		repo:           defaultRepo,
		CacheTTL:       defaultCacheTTL,
		httpClient:     &http.Client{Timeout: 10 * time.Second},
	}
}

func (c *Checker) Check(ctx context.Context) Result {
	result := Result{CurrentVersion: c.currentVersion}
	if c.currentVersion == "" {
		return result
	}

	release, ok := c.cachedRelease()
	if !ok {
		var err error
		release, err = c.fetchLatestRelease(ctx)
		if err != nil {
			return result
		}
		c.StoreRelease(release)
	}

	latest := normalizeVersion(release.TagName)
	if latest == "" {
		return result
	}

	result.LatestVersion = latest
	result.ReleaseURL = release.HtmlURL
	result.UpdateAvailable = CompareVersions(c.currentVersion, latest) < 0
	return result
}

func (c *Checker) cachedRelease() (CachedRelease, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cache.TagName == "" || time.Since(c.cache.FetchedAt) >= c.CacheTTL {
		return CachedRelease{}, false
	}
	return c.cache, true
}

func (c *Checker) StoreRelease(release CachedRelease) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cache = release
}

func (c *Checker) fetchLatestRelease(ctx context.Context) (CachedRelease, error) {
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		githubAPIBaseURL+c.repo+"/releases/latest",
		nil,
	)
	if err != nil {
		return CachedRelease{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", githubUserAgent)

	res, err := c.httpClient.Do(req)
	if err != nil {
		return CachedRelease{}, err
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return CachedRelease{}, fmt.Errorf("github releases: status %d: %s", res.StatusCode, strings.TrimSpace(string(body)))
	}

	var payload githubRelease
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		return CachedRelease{}, err
	}
	tagName := strings.TrimSpace(payload.TagName)
	if tagName == "" {
		return CachedRelease{}, fmt.Errorf("github releases: empty tag_name")
	}

	return CachedRelease{
		FetchedAt: time.Now(),
		TagName:   tagName,
		HtmlURL:   strings.TrimSpace(payload.HTMLURL),
	}, nil
}

func normalizeVersion(v string) string {
	return strings.TrimPrefix(strings.TrimSpace(v), "v")
}

func CompareVersions(current, latest string) int {
	currentParts := versionParts(normalizeVersion(current))
	latestParts := versionParts(normalizeVersion(latest))
	maxLen := len(currentParts)
	if len(latestParts) > maxLen {
		maxLen = len(latestParts)
	}
	for i := 0; i < maxLen; i++ {
		var currentPart, latestPart int
		if i < len(currentParts) {
			currentPart = currentParts[i]
		}
		if i < len(latestParts) {
			latestPart = latestParts[i]
		}
		switch {
		case currentPart < latestPart:
			return -1
		case currentPart > latestPart:
			return 1
		}
	}
	return 0
}

func versionParts(v string) []int {
	rawParts := strings.Split(v, ".")
	parts := make([]int, 0, len(rawParts))
	for _, part := range rawParts {
		part = strings.SplitN(part, "-", 2)[0]
		part = strings.SplitN(part, "+", 2)[0]
		n, err := strconv.Atoi(part)
		if err != nil {
			n = 0
		}
		parts = append(parts, n)
	}
	return parts
}
