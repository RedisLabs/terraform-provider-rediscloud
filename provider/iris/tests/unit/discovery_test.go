package unit_test

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// accountPath is the route, on the host that serves the global API, that the provider asks for the account's home endpoint.
const accountPath = "/api/ultra/global/v1alpha1/accounts/me"

// With no iris_url, the provider finds the Iris gateway from ultra_url: it asks that host for the
// account's home endpoint on the first Iris request and uses the endpoint's path there. The
// endpoint here names a host that nothing listens on, so the service only works if just its
// /gateway path is used, on the host that was configured.
func TestIrisServicesAreFoundFromTheUltraURL(t *testing.T) {
	f, _ := newFixture(t)
	var lookups atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "test-key", r.Header.Get("x-api-key"))
		assert.Equal(t, "test-secret", r.Header.Get("x-api-secret-key"))
		if r.URL.Path == accountPath {
			lookups.Add(1)
			write(w, map[string]any{
				"spec": map[string]any{"account_name": "Team Account", "account_slug": "team-account", "home_locale": "us"},
				"status": map[string]any{
					"home": map[string]any{"cloud": "aws", "endpoint": "https://regional.invalid/gateway", "management_cell_id": "mgmt-0", "region": "us-east-1"},
					"id":   "761978", "state": "active",
				},
			})
			return
		}
		// The fixture is the gateway and expects the service's bearer token, which these Cloud
		// credentials stand in for; the credentials themselves are checked above.
		r.Header.Set("Authorization", "Bearer identity-token")
		f.serve(w, r)
	}))
	t.Cleanup(server.Close)

	resource.UnitTest(t, resource.TestCase{Steps: []resource.TestStep{{
		ProtoV5ProviderFactories: factories(t),
		ConfigFile:               config.StaticFile("testdata/discovery.tf"),
		ConfigVariables:          config.Variables{"ultra_url": config.StringVariable(server.URL)},
		Check:                    resource.TestCheckResourceAttr("rediscloud_iris_identity_api_key.key", "name", "local-environment-test"),
	}}})
	// Terraform starts the provider anew for each command (apply, refresh, destroy), and each
	// process asks once, so the count is that of the commands that used Iris, not of the requests.
	require.Positive(t, lookups.Load())
	require.LessOrEqual(t, lookups.Load(), int32(3))
	f.mu.Lock()
	defer f.mu.Unlock()
	require.Equal(t, 1, f.creates)
	require.Equal(t, 1, f.deletes)
}
