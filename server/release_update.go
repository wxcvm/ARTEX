package server

import (
	"context"
	"net/url"
	"os"
	"strings"
)

// Release mirror chain.
//
// api.github.com is rate-limited per IP (60/hour unauthenticated) and is
// unreachable or reset from some networks, which used to make "check update"
// dead-end. These read-only mirrors serve the same JSON for the same path, so the
// lookup falls back without changing shape. ARTEX_RELEASE_API_MIRRORS overrides
// the whole list (comma-separated API base URLs, first entry wins).
var releaseAPIFallbacks = []string{
	"https://gh-proxy.com/https://api.github.com",
	"https://ghproxy.net/https://api.github.com",
	"https://mirror.ghproxy.com/https://api.github.com",
}

// releaseEndpointsKey lets tests inject local endpoints instead of the real ones.
type releaseEndpointsKey struct{}

// releaseAPIEndpoints returns the canonical endpoint followed by the mirror
// chain, honouring ARTEX_RELEASE_API_MIRRORS when set.
func releaseAPIEndpoints() []string {
	if raw := strings.TrimSpace(os.Getenv("ARTEX_RELEASE_API_MIRRORS")); raw != "" {
		var out []string
		for _, part := range strings.Split(raw, ",") {
			if base := strings.TrimRight(strings.TrimSpace(part), "/"); base != "" {
				out = append(out, base)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return append([]string{"https://api.github.com"}, releaseAPIFallbacks...)
}

// releaseAPIEndpointsFor prefers the endpoints injected by a test.
func releaseAPIEndpointsFor(ctx context.Context) []string {
	if v, ok := ctx.Value(releaseEndpointsKey{}).([]string); ok && len(v) > 0 {
		return v
	}
	return releaseAPIEndpoints()
}

// endpointShort is the host of an endpoint, for error messages a human can read
// (mirror base URLs are long and repetitive).
func endpointShort(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" {
		return endpoint
	}
	return u.Host
}

// joinErrors renders every failed hop on one line so the caller can surface WHY
// the release check failed instead of a bare "unavailable".
func joinErrors(errs []error) string {
	msgs := make([]string, 0, len(errs))
	for _, err := range errs {
		if err != nil {
			msgs = append(msgs, err.Error())
		}
	}
	return strings.Join(msgs, "; ")
}
