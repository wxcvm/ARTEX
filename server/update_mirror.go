package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/Autumn-27/artex/selfupdate"
)

// Mirror-aware release lookup.
//
// The 0.6.0 update path could fall back to read-only mirrors when api.github.com
// was rate-limited or reset (ARTEX_RELEASE_API_MIRRORS + the built-in list),
// while the migrated self-update path only knew the canonical endpoint. Both are
// now one path: canonical first, then the mirror chain, and the caller gets the
// same *selfupdate.Release either way so version comparison, asset selection,
// signature verification and rollback stay in one place.

// fetchLatestWithMirrors queries GitHub and, on failure, every configured mirror
// in order. All failures are joined so the UI can say WHY the check failed
// instead of showing a bare error.
//
// When the context carries injected endpoints (tests), the canonical GitHub call
// is skipped entirely: the injected list is the whole chain, so a unit test never
// touches the network.
func fetchLatestWithMirrors(ctx context.Context, client *http.Client) (*selfupdate.Release, error) {
	if injected, ok := ctx.Value(releaseEndpointsKey{}).([]string); ok && len(injected) > 0 {
		return fetchReleaseFromEndpoints(ctx, client, injected)
	}
	rel, err := selfupdate.FetchLatest(ctx, client)
	if err == nil {
		return rel, nil
	}
	errs := []error{err}
	for _, endpoint := range releaseAPIEndpoints() {
		if isCanonicalGitHubAPI(endpoint) {
			continue // already tried above
		}
		rel, mErr := fetchReleaseFromEndpoint(ctx, client, endpoint)
		if mErr == nil {
			return rel, nil
		}
		errs = append(errs, fmt.Errorf("%s: %w", endpointShort(endpoint), mErr))
	}
	return nil, fmt.Errorf("release check failed on all endpoints: %s", joinErrors(errs))
}

// fetchReleaseFromEndpoints tries each endpoint in order and joins every failure.
func fetchReleaseFromEndpoints(ctx context.Context, client *http.Client, endpoints []string) (*selfupdate.Release, error) {
	errs := make([]error, 0, len(endpoints))
	for _, endpoint := range endpoints {
		rel, err := fetchReleaseFromEndpoint(ctx, client, endpoint)
		if err == nil {
			return rel, nil
		}
		errs = append(errs, fmt.Errorf("%s: %w", endpointShort(endpoint), err))
	}
	return nil, fmt.Errorf("release check failed on all endpoints: %s", joinErrors(errs))
}

// isCanonicalGitHubAPI reports whether the endpoint is the official API host,
// which selfupdate.FetchLatest has already queried.
func isCanonicalGitHubAPI(endpoint string) bool {
	return strings.HasSuffix(strings.TrimRight(endpoint, "/"), "api.github.com")
}

// fetchReleaseFromEndpoint reads releases/latest from an API base URL. Mirrors are
// plain proxies in front of api.github.com, so the path and the response shape are
// identical; the result is decoded straight into selfupdate.Release so downstream
// code cannot tell the two sources apart.
func fetchReleaseFromEndpoint(ctx context.Context, client *http.Client, base string) (*selfupdate.Release, error) {
	u := strings.TrimRight(base, "/") + "/repos/" + selfupdate.Repo + "/releases/latest"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "artex-selfupdate")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("mirror returned %d", resp.StatusCode)
	}
	var rel selfupdate.Release
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, fmt.Errorf("解析 Release 失败: %w", err)
	}
	if strings.TrimSpace(rel.TagName) == "" {
		return nil, fmt.Errorf("Release 缺少 tag")
	}
	return &rel, nil
}
