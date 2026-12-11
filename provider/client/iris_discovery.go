package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// IrisDiscoveryTimeout bounds the one lookup that finds the Iris gateway.
const IrisDiscoveryTimeout = 30 * time.Second

// irisAccountPath is the route, relative to the host that serves the global API, that describes
// the calling account, including the regional endpoint its services live behind.
const irisAccountPath = "/api/ultra/global/v1alpha1/accounts/me"

// DiscoverIrisURL asks config.URL, the host that serves the global API, for the account's home
// endpoint and returns config.URL extended with that endpoint's path, for example
// /api/ultra/aws-use1-0, as the shared Iris gateway. The caller adds the per-service paths.
// Only the path is used: the scheme and host stay those of config.URL, which is the host that
// accepts the credentials, so they never go to a host named in a response. The lookup never
// follows a redirect, for the same reason.
//
// A host that does not serve the route has no gateway to find; the error says to set ultra_url to
// ask another host, or iris_url, which skips this lookup entirely.
func DiscoverIrisURL(ctx context.Context, config IrisServiceConfig) (string, error) {
	lookup, err := NewIrisServiceClient(config)
	if err != nil {
		return "", err
	}
	// Only the field used here is declared; the rest of the account document may change
	// without affecting discovery.
	var account struct {
		Status struct {
			Home struct {
				Endpoint string `json:"endpoint"`
			} `json:"home"`
		} `json:"status"`
	}
	where := strings.TrimRight(config.URL, "/") + irisAccountPath
	if err = lookup.Do(ctx, http.MethodGet, irisAccountPath, nil, nil, &account); err != nil {
		return "", fmt.Errorf("find the Iris gateway: look up the home endpoint of the account at %s: %w (set iris_url to use a gateway directly, or ultra_url to look it up elsewhere)", where, err)
	}
	raw := strings.TrimSpace(account.Status.Home.Endpoint)
	if raw == "" {
		return "", fmt.Errorf("find the Iris gateway: the account document at %s has no status.home.endpoint (set iris_url to use a gateway directly, or ultra_url to look it up elsewhere)", where)
	}
	// Require an absolute URL so that a malformed value is reported instead of being read as a
	// path; its own host is deliberately ignored.
	endpoint, err := url.Parse(raw)
	if err != nil || !endpoint.IsAbs() || endpoint.Host == "" {
		return "", fmt.Errorf("find the Iris gateway: home endpoint %q is not an absolute URL (set iris_url to use a gateway directly, or ultra_url to look it up elsewhere)", raw)
	}
	return strings.TrimRight(config.URL, "/") + strings.TrimRight(endpoint.EscapedPath(), "/"), nil
}

// IrisGateway finds the shared Iris gateway when it is first needed and keeps it for the rest of
// the run. Both services share one, so the account is asked once however many Iris resources
// there are, and not at all by a configuration that has none. A failed lookup is not kept: the
// next request asks again, so a brief outage does not fail every later Iris request.
type IrisGateway struct {
	lookup IrisServiceConfig

	mu  sync.Mutex // held during the lookup, so concurrent first requests wait for one answer
	url string     // empty until a lookup has succeeded
}

// NewIrisGateway returns a gateway to be found with lookup, whose URL is the host that serves the global API.
func NewIrisGateway(lookup IrisServiceConfig) *IrisGateway {
	return &IrisGateway{lookup: lookup}
}

// URL returns the gateway, finding it first if that has not happened yet.
func (g *IrisGateway) URL(ctx context.Context) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.url == "" {
		ctx, cancel := context.WithTimeout(ctx, IrisDiscoveryTimeout)
		defer cancel()
		found, err := DiscoverIrisURL(ctx, g.lookup)
		if err != nil {
			return "", err
		}
		g.url = found
	}
	return g.url, nil
}
