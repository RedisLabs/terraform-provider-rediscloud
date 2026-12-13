package client

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The account document the global API returns; only status.home.endpoint is used.
const accountDocument = `{
  "spec": {"account_name": "Team Account", "account_slug": "team-account", "home_locale": "us"},
  "status": {
    "home": {"cloud": "aws", "endpoint": %q, "management_cell_id": "mgmt-0", "region": "us-east-1"},
    "id": "761978",
    "state": "active"
  }
}`

// Only the path of the home endpoint is used. Its host, here one that nothing listens on, is
// ignored so that credentials stay with the configured iris_url.
func TestDiscoverIrisURLAppendsThePathOfTheHomeEndpoint(t *testing.T) {
	var endpoint string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/base/api/ultra/global/v1alpha1/accounts/me", r.URL.Path)
		assert.Equal(t, "test-key", r.Header.Get("x-api-key"))
		assert.Equal(t, "test-secret", r.Header.Get("x-api-secret-key"))
		assert.Equal(t, "terraform-provider-rediscloud/1.2.3 (iris)", r.UserAgent())
		_, _ = fmt.Fprintf(w, accountDocument, endpoint)
	}))
	defer server.Close()

	for name, tc := range map[string]struct{ home, want string }{
		"regional endpoint on another host": {"https://regional.example.com/api/ultra/aws-use1-0", "/base/api/ultra/aws-use1-0"},
		"trailing slash is removed":         {"https://regional.example.com/api/ultra/aws-use1-0/", "/base/api/ultra/aws-use1-0"},
		"surrounding space is ignored":      {" https://regional.example.com/api/ultra/aws-use1-0 ", "/base/api/ultra/aws-use1-0"},
		"endpoint without a path":           {"https://regional.example.com", "/base"},
	} {
		t.Run(name, func(t *testing.T) {
			endpoint = tc.home
			got, err := DiscoverIrisURL(context.Background(), IrisServiceConfig{URL: server.URL + "/base/", APIKey: "test-key", SecretKey: "test-secret", Version: "1.2.3"})
			require.NoError(t, err)
			require.Equal(t, server.URL+tc.want, got)
		})
	}
}

// A Cloud host that does not serve the account route, as in a QA environment whose Cloud API is
// not the host that serves Iris, has no gateway to find. The error names the escape hatch.
func TestDiscoverIrisURLReportsAMissingAccountRoute(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	_, err := DiscoverIrisURL(context.Background(), IrisServiceConfig{URL: server.URL, APIKey: "test-key", SecretKey: "test-secret"})
	require.ErrorContains(t, err, "HTTP 404")
	require.ErrorContains(t, err, server.URL+"/api/ultra/global/v1alpha1/accounts/me")
	require.ErrorContains(t, err, "set iris_url")
}

func TestDiscoverIrisURLRejectsUnusableAnswers(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
		want   string
	}{
		"unauthorised":       {http.StatusUnauthorized, `{"title":"Denied"}`, "HTTP 401"},
		"server error":       {http.StatusBadGateway, `bad gateway`, "HTTP 502"},
		"no home":            {http.StatusOK, `{"status":{}}`, "no status.home.endpoint"},
		"empty endpoint":     {http.StatusOK, `{"status":{"home":{"endpoint":"  "}}}`, "no status.home.endpoint"},
		"not json":           {http.StatusOK, `<html>login</html>`, "invalid JSON"},
		"endpoint not a URL": {http.StatusOK, `{"status":{"home":{"endpoint":"cloud.example.com"}}}`, "not an absolute URL"},
		"endpoint is a path": {http.StatusOK, `{"status":{"home":{"endpoint":"/api/ultra/aws-use1-0"}}}`, "not an absolute URL"},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			_, err := DiscoverIrisURL(context.Background(), IrisServiceConfig{URL: server.URL, APIKey: "test-key", SecretKey: "test-secret"})
			require.ErrorContains(t, err, tc.want)
		})
	}
}

// Credentials go to the configured host only. A redirect, for example to a login page on
// another host, must not carry them along, and is an error rather than a missing route.
func TestDiscoverIrisURLDoesNotFollowRedirects(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("the redirect target received %s with key %q", r.URL.Path, r.Header.Get("x-api-key"))
	}))
	defer other.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusFound)
	}))
	defer server.Close()
	_, err := DiscoverIrisURL(context.Background(), IrisServiceConfig{URL: server.URL, APIKey: "test-key", SecretKey: "test-secret"})
	require.Error(t, err)
}

// The gateway is found when the first request is made, once for both services, and not before:
// a configuration that never uses Iris must not make the lookup.
func TestIrisGatewayIsFoundOnFirstUseAndKept(t *testing.T) {
	var lookups atomic.Int32
	paths := make(chan string, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/ultra/global/v1alpha1/accounts/me" {
			lookups.Add(1)
			_, _ = fmt.Fprintf(w, accountDocument, "https://regional.example.com/api/ultra/aws-use1-0")
			return
		}
		paths <- r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	credentials := IrisServiceConfig{APIKey: "test-key", SecretKey: "test-secret"}
	gateway := NewIrisGateway(IrisServiceConfig{URL: server.URL, APIKey: "test-key", SecretKey: "test-secret"})
	agentMemory, identity := credentials, credentials
	agentMemory.Gateway = gateway
	identity.Gateway, identity.Path = gateway, IrisIdentityPath
	memoryClient, err := NewIrisServiceClient(agentMemory)
	require.NoError(t, err)
	identityClient, err := NewIrisServiceClient(identity)
	require.NoError(t, err)
	require.Zero(t, lookups.Load(), "building the clients must not ask the account")

	require.NoError(t, memoryClient.Do(context.Background(), http.MethodGet, "/v1/iris/agent-memory/stores", nil, nil, nil))
	require.Equal(t, "/api/ultra/aws-use1-0/v1/iris/agent-memory/stores", <-paths)
	require.NoError(t, identityClient.Do(context.Background(), http.MethodGet, "/api-keys", nil, nil, nil))
	require.Equal(t, "/api/ultra/aws-use1-0/v1/iris/identity/api-keys", <-paths)
	require.EqualValues(t, 1, lookups.Load())
}

// A failed lookup is not kept, so a brief outage of the global API does not fail every later
// Iris request of the run.
func TestIrisGatewayAsksAgainAfterAFailedLookup(t *testing.T) {
	var lookups atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/ultra/global/v1alpha1/accounts/me" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if lookups.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = fmt.Fprintf(w, accountDocument, "https://regional.example.com/api/ultra/aws-use1-0")
	}))
	defer server.Close()
	gateway := NewIrisGateway(IrisServiceConfig{URL: server.URL, APIKey: "test-key", SecretKey: "test-secret"})
	service, err := NewIrisServiceClient(IrisServiceConfig{Gateway: gateway, APIKey: "test-key", SecretKey: "test-secret"})
	require.NoError(t, err)

	err = service.Do(context.Background(), http.MethodGet, "/v1/iris/agent-memory/stores", nil, nil, nil)
	require.ErrorContains(t, err, "HTTP 503")
	require.NoError(t, service.Do(context.Background(), http.MethodGet, "/v1/iris/agent-memory/stores", nil, nil, nil))
	require.EqualValues(t, 2, lookups.Load())
}

func TestIrisServiceWithAGatewayStillNeedsCredentials(t *testing.T) {
	_, err := NewIrisServiceClient(IrisServiceConfig{Gateway: NewIrisGateway(IrisServiceConfig{URL: "https://cloud.example.com"})})
	require.ErrorContains(t, err, "bearer token or Redis Cloud API key and secret")
}
