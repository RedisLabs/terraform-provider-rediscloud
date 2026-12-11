package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	fwprovider "github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIrisProviderConfiguration(t *testing.T) {
	t.Setenv("REDISCLOUD_ACCESS_KEY", "")
	t.Setenv("REDISCLOUD_SECRET_KEY", "")
	for _, setting := range irisSettings {
		t.Setenv(setting.env, "")
	}
	t.Setenv("REDISULTRA_IRIS_URL", "https://identity.example.com/prefix")
	t.Setenv("REDISCLOUD_IRIS_IDENTITY_TOKEN", "environment-token")
	services, err := irisClients(map[string]string{}, "test")
	require.NoError(t, err)
	require.Len(t, services, 1)
	require.NotNil(t, services["identity"])
	services, err = irisClients(map[string]string{"iris_url": "https://memory.example.com", "iris_agent_memory_token": "other-token"}, "test")
	require.NoError(t, err)
	require.Len(t, services, 2)
	t.Setenv("REDISULTRA_IRIS_URL", "")
	t.Setenv("REDISCLOUD_IRIS_IDENTITY_TOKEN", "")
	_, err = irisClients(map[string]string{"iris_agent_memory_token": "only-token"}, "test")
	require.ErrorContains(t, err, "iris_url")
	_, err = irisClients(map[string]string{"iris_url": "https://memory.example.com"}, "test")
	require.ErrorContains(t, err, "bearer token")
}

func TestIrisRejectsIncompleteCloudCredentials(t *testing.T) {
	t.Setenv("REDISCLOUD_ACCESS_KEY", "")
	t.Setenv("REDISCLOUD_SECRET_KEY", "")
	for _, setting := range irisSettings {
		t.Setenv(setting.env, "")
	}
	for _, credentials := range []map[string]string{{"api_key": "key"}, {"secret_key": "secret"}} {
		credentials["iris_url"] = "https://identity.example.com"
		credentials["iris_identity_token"] = "bearer"
		_, err := irisClients(credentials, "test")
		require.ErrorContains(t, err, "api_key and secret_key must be provided together")
	}
	_, err := irisClients(map[string]string{"iris_url": "https://identity.example.com", "iris_identity_token": "bearer"}, "test")
	require.NoError(t, err)
}

func TestSDKValidatesIrisWithoutOwningItsClients(t *testing.T) {
	t.Setenv("REDISCLOUD_ACCESS_KEY", "")
	t.Setenv("REDISCLOUD_SECRET_KEY", "")
	for _, setting := range irisSettings {
		t.Setenv(setting.env, "")
	}
	p := NewSdkProvider("test")()
	data := schema.TestResourceDataRaw(t, p.Schema, map[string]any{"iris_url": "https://identity.example.com", "iris_identity_token": "bearer"})
	configured, d := p.ConfigureContextFunc(context.Background(), data)
	require.False(t, d.HasError(), d)
	require.Nil(t, configured.(*client.ApiClient).Iris)
	bad := schema.TestResourceDataRaw(t, p.Schema, map[string]any{"iris_url": "http://identity.example.com", "iris_identity_token": "bearer"})
	_, d = p.ConfigureContextFunc(context.Background(), bad)
	require.True(t, d.HasError())
}

func TestIrisClientsIncludeProviderVersion(t *testing.T) {
	for _, setting := range irisSettings {
		t.Setenv(setting.env, "")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "terraform-provider-rediscloud/1.2.3 (iris)", req.UserAgent())
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	services, err := irisClients(map[string]string{"iris_url": server.URL, "iris_identity_token": "test-token", "api_key": "test-key", "secret_key": "test-secret"}, "1.2.3")
	require.NoError(t, err)
	require.NoError(t, services["identity"].Do(context.Background(), http.MethodGet, "/api-keys", nil, nil, nil))
}

func TestIrisSharedGatewayRoutesBothServices(t *testing.T) {
	for _, source := range []string{"environment", "provider argument"} {
		t.Run(source, func(t *testing.T) {
			for _, setting := range irisSettings {
				t.Setenv(setting.env, "")
			}
			paths := make(chan string, 2)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				assert.Equal(t, "test-key", req.Header.Get("x-api-key"))
				assert.Equal(t, "test-secret", req.Header.Get("x-api-secret-key"))
				paths <- req.URL.Path
				w.WriteHeader(http.StatusNoContent)
			}))
			defer server.Close()
			values := map[string]string{"api_key": "test-key", "secret_key": "test-secret"}
			if source == "environment" {
				t.Setenv("REDISULTRA_IRIS_URL", server.URL+"/proxy/")
			} else {
				t.Setenv("REDISULTRA_IRIS_URL", "https://unused.example.com")
				values["iris_url"] = server.URL + "/proxy/"
			}
			services, err := irisClients(values, "test")
			require.NoError(t, err)
			require.Len(t, services, 2)
			require.NoError(t, services["agent-memory"].Do(context.Background(), http.MethodGet, "/v1/iris/agent-memory/stores", nil, nil, nil))
			require.Equal(t, "/proxy/v1/iris/agent-memory/stores", <-paths)
			require.NoError(t, services["identity"].Do(context.Background(), http.MethodGet, "/api-keys", nil, nil, nil))
			require.Equal(t, "/proxy/v1/iris/identity/api-keys", <-paths)
		})
	}
}

// The environment variables are part of the interface, so a rename must be deliberate.
func TestIrisSettingsEnvironmentVariables(t *testing.T) {
	env := map[string]string{}
	for _, setting := range irisSettings {
		env[setting.name] = setting.env
	}
	require.Equal(t, map[string]string{
		"iris_url":                "REDISULTRA_IRIS_URL",
		"ultra_url":               "REDISULTRA_URL",
		"iris_agent_memory_token": "REDISCLOUD_IRIS_AGENT_MEMORY_TOKEN",
		"iris_identity_token":     "REDISCLOUD_IRIS_IDENTITY_TOKEN",
	}, env)
}

// A setting that is unknown while planning, for example one read from a resource
// that does not exist yet, is a configured expression and not a missing value.
// Treating it as an empty string would silently fall back to the default URL or
// drop the credential, so every connection setting must be reported instead.
func TestUnknownProviderSettingsAreReported(t *testing.T) {
	for _, name := range []string{"url", "api_key", "secret_key", "iris_url", "ultra_url", "iris_agent_memory_token", "iris_identity_token"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			p := NewFrameworkProvider("test")()
			var schemaResponse fwprovider.SchemaResponse
			p.Schema(ctx, fwprovider.SchemaRequest{}, &schemaResponse)
			object := schemaResponse.Schema.Type().TerraformType(ctx).(tftypes.Object)
			values := map[string]tftypes.Value{}
			for attribute, kind := range object.AttributeTypes {
				values[attribute] = tftypes.NewValue(kind, nil)
			}
			values[name] = tftypes.NewValue(tftypes.String, tftypes.UnknownValue)

			var response fwprovider.ConfigureResponse
			p.Configure(ctx, fwprovider.ConfigureRequest{Config: tfsdk.Config{Schema: schemaResponse.Schema, Raw: tftypes.NewValue(object, values)}}, &response)
			require.True(t, response.Diagnostics.HasError())
			require.Equal(t, "Unknown provider setting", response.Diagnostics.Errors()[0].Summary())
			require.Contains(t, response.Diagnostics.Errors()[0].Detail(), name)
		})
	}
}

// iris_url is the escape hatch: it names the gateway, so the account is never asked about it, and
// ultra_url, which would be asked, is not used, or even checked.
func TestIrisURLBypassesDiscovery(t *testing.T) {
	for _, setting := range irisSettings {
		t.Setenv(setting.env, "")
	}
	var lookups atomic.Int32
	paths := make(chan string, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/proxy/api/ultra/global/v1alpha1/accounts/me" || req.URL.Path == "/api/ultra/global/v1alpha1/accounts/me" {
			lookups.Add(1)
		}
		paths <- req.URL.Path
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	// The global API host points at the same server, to show it is not consulted either.
	services, err := irisClients(map[string]string{"ultra_url": server.URL, "api_key": "test-key", "secret_key": "test-secret", "iris_url": server.URL + "/proxy"}, "test")
	require.NoError(t, err)
	require.NoError(t, services["agent-memory"].Do(context.Background(), http.MethodGet, "/v1/iris/agent-memory/stores", nil, nil, nil))
	require.Equal(t, "/proxy/v1/iris/agent-memory/stores", <-paths)
	require.Zero(t, lookups.Load())

	_, err = irisClients(map[string]string{"ultra_url": "ftp://unusable", "api_key": "test-key", "secret_key": "test-secret", "iris_url": server.URL}, "test")
	require.NoError(t, err)
}

// Without iris_url, the Cloud key and secret are enough: both services find their gateway from
// ultra_url, on the first request and not before. The Cloud URL plays no part, so it may name a
// host that does not serve the global API.
func TestIrisServicesFindTheirGatewayFromTheUltraURL(t *testing.T) {
	for _, setting := range irisSettings {
		t.Setenv(setting.env, "")
	}
	var lookups atomic.Int32
	paths := make(chan string, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "test-key", req.Header.Get("x-api-key"))
		assert.Equal(t, "test-secret", req.Header.Get("x-api-secret-key"))
		if req.URL.Path == "/api/ultra/global/v1alpha1/accounts/me" {
			lookups.Add(1)
			_, _ = w.Write([]byte(`{"status":{"home":{"endpoint":"https://regional.example.com/api/ultra/aws-use1-0/"}}}`))
			return
		}
		paths <- req.URL.Path
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	// A trailing slash on ultra_url is harmless, and the Cloud URL is not a place to look.
	services, err := irisClients(map[string]string{"url": "https://cloud-api.invalid/v1", "ultra_url": server.URL + "/", "api_key": "test-key", "secret_key": "test-secret"}, "test")
	require.NoError(t, err)
	require.Len(t, services, 2)
	require.Zero(t, lookups.Load(), "configuring the provider must not ask the account")

	require.NoError(t, services["agent-memory"].Do(context.Background(), http.MethodGet, "/v1/iris/agent-memory/stores", nil, nil, nil))
	require.Equal(t, "/api/ultra/aws-use1-0/v1/iris/agent-memory/stores", <-paths)
	require.NoError(t, services["identity"].Do(context.Background(), http.MethodGet, "/api-keys", nil, nil, nil))
	require.Equal(t, "/api/ultra/aws-use1-0/v1/iris/identity/api-keys", <-paths)
	require.EqualValues(t, 1, lookups.Load())
}

// REDISULTRA_URL stands in for ultra_url, like the other settings' variables.
func TestIrisServicesFindTheirGatewayFromTheUltraURLEnvironmentVariable(t *testing.T) {
	for _, setting := range irisSettings {
		t.Setenv(setting.env, "")
	}
	var lookups atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/api/ultra/global/v1alpha1/accounts/me" {
			lookups.Add(1)
			_, _ = w.Write([]byte(`{"status":{"home":{"endpoint":"https://regional.example.com/api/ultra/aws-use1-0"}}}`))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	t.Setenv("REDISULTRA_URL", server.URL)
	services, err := irisClients(map[string]string{"api_key": "test-key", "secret_key": "test-secret"}, "test")
	require.NoError(t, err)
	require.NoError(t, services["identity"].Do(context.Background(), http.MethodGet, "/api-keys", nil, nil, nil))
	require.EqualValues(t, 1, lookups.Load())
}

// The global API is asked at the default host unless ultra_url names another, and never at the
// Cloud URL, which the Cloud API may not share with it.
func TestIrisDiscoveryDefaultsToTheGlobalAPIHost(t *testing.T) {
	require.Equal(t, "https://cloud.redis.io", discoveryURL(map[string]string{}))
	require.Equal(t, "https://cloud.redis.io", discoveryURL(map[string]string{"url": "https://capi.example.com/v1"}))
	require.Equal(t, "https://app.example.com", discoveryURL(map[string]string{"url": "https://capi.example.com/v1", "ultra_url": "https://app.example.com"}))
}

// A host that could not be asked is reported when the provider is configured, naming the setting.
func TestIrisDiscoveryRejectsAnUnusableUltraURL(t *testing.T) {
	for _, setting := range irisSettings {
		t.Setenv(setting.env, "")
	}
	for _, unusable := range []string{"ftp://cloud.example.com", "http://cloud.example.com", "https://user:password@cloud.example.com", "https://cloud.example.com?x=1", "cloud.example.com"} {
		_, err := irisClients(map[string]string{"ultra_url": unusable, "api_key": "test-key", "secret_key": "test-secret"}, "test")
		require.ErrorContains(t, err, "ultra_url", unusable)
	}
}

// The Cloud credentials are what authenticate the lookup, so a configuration without them, or one
// that supplies an Iris token and so must name its gateway, does not get discovered services.
func TestIrisServicesAreNotDiscoveredWithoutCloudCredentials(t *testing.T) {
	for _, setting := range irisSettings {
		t.Setenv(setting.env, "")
	}
	services, err := irisClients(map[string]string{"ultra_url": "https://cloud.example.com"}, "test")
	require.NoError(t, err)
	require.Empty(t, services)

	_, err = irisClients(map[string]string{"ultra_url": "https://cloud.example.com", "api_key": "test-key", "secret_key": "test-secret", "iris_identity_token": "bearer"}, "test")
	require.ErrorContains(t, err, "iris_url is required when an Iris token is set")
}
