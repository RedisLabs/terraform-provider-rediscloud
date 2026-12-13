package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	fwprovider "github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tfprotov5"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveCloudCredential(t *testing.T) {
	t.Setenv("TEST_CLOUD_CREDENTIAL", "from-environment")
	configured, empty := "configured", ""
	assert.Equal(t, "from-environment", resolveCloudCredential(nil, "TEST_CLOUD_CREDENTIAL"))
	assert.Equal(t, "configured", resolveCloudCredential(&configured, "TEST_CLOUD_CREDENTIAL"))
	// An explicit empty value refuses the inherited credential.
	assert.Empty(t, resolveCloudCredential(&empty, "TEST_CLOUD_CREDENTIAL"))
}

// configuredIris is what one half of the mux made of a provider block: the first
// error it reported, or the headers its Agent Memory client sent to the gateway.
type configuredIris struct {
	failure string
	headers http.Header
	api     *client.ApiClient
}

// configureBothHalves configures the Framework and the SDK provider with the same
// provider block and returns what each one built, so a test can require that the
// two halves agree. The Iris gateway is a local server that records the headers.
func configureBothHalves(t *testing.T, block map[string]string) map[string]configuredIris {
	t.Helper()
	received := make(chan http.Header, 2)
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		received <- req.Header.Clone()
		_, _ = w.Write([]byte(`{"items":[]}`))
	}))
	t.Cleanup(gateway.Close)
	block["iris_url"] = gateway.URL

	outcome := func(failure string, wrapped *client.ApiClient) configuredIris {
		if failure != "" {
			return configuredIris{failure: failure}
		}
		require.Contains(t, wrapped.Iris, "agent-memory")
		require.NoError(t, wrapped.Iris["agent-memory"].Do(context.Background(), http.MethodGet, "/v1/iris/agent-memory/stores", nil, nil, nil))
		return configuredIris{headers: <-received, api: wrapped}
	}

	ctx := context.Background()
	results := map[string]configuredIris{}

	framework := NewFrameworkProvider("test")()
	var schemaResponse fwprovider.SchemaResponse
	framework.Schema(ctx, fwprovider.SchemaRequest{}, &schemaResponse)
	object := schemaResponse.Schema.Type().TerraformType(ctx).(tftypes.Object)
	values := map[string]tftypes.Value{}
	for attribute, kind := range object.AttributeTypes {
		values[attribute] = tftypes.NewValue(kind, nil)
		if value, ok := block[attribute]; ok {
			values[attribute] = tftypes.NewValue(kind, value)
		}
	}
	var response fwprovider.ConfigureResponse
	framework.Configure(ctx, fwprovider.ConfigureRequest{Config: tfsdk.Config{Schema: schemaResponse.Schema, Raw: tftypes.NewValue(object, values)}}, &response)
	if response.Diagnostics.HasError() {
		results["framework"] = outcome(response.Diagnostics.Errors()[0].Summary()+": "+response.Diagnostics.Errors()[0].Detail(), nil)
	} else {
		results["framework"] = outcome("", response.ResourceData.(*client.ApiClient))
	}

	sdk := NewSdkProvider("test")()
	server := schema.NewGRPCProviderServer(sdk)
	sdkSchema, err := server.GetProviderSchema(ctx, &tfprotov5.GetProviderSchemaRequest{})
	require.NoError(t, err)
	sdkObject := sdkSchema.Provider.ValueType().(tftypes.Object)
	sdkValues := map[string]tftypes.Value{}
	for attribute, kind := range sdkObject.AttributeTypes {
		sdkValues[attribute] = tftypes.NewValue(kind, nil)
		if value, ok := block[attribute]; ok {
			sdkValues[attribute] = tftypes.NewValue(kind, value)
		}
	}
	config, err := tfprotov5.NewDynamicValue(sdkObject, tftypes.NewValue(sdkObject, sdkValues))
	require.NoError(t, err)
	configured, err := server.ConfigureProvider(ctx, &tfprotov5.ConfigureProviderRequest{TerraformVersion: "1.16.7", Config: &config})
	require.NoError(t, err)
	failure := ""
	for _, diagnostic := range configured.Diagnostics {
		if diagnostic.Severity == tfprotov5.DiagnosticSeverityError {
			failure = diagnostic.Summary + ": " + diagnostic.Detail
			break
		}
	}
	// The SDK half only validates Iris; the Framework half owns its clients. The
	// SDK result therefore carries the configuration error but no headers.
	results["sdk"] = configuredIris{failure: failure}
	if failure == "" {
		results["sdk"] = configuredIris{api: sdk.Meta().(*client.ApiClient)}
	}
	return results
}

// The Cloud client and the Iris services must be given the same credentials, in
// both halves of the mux. A configured value, even an empty one, replaces the
// environment, so an inherited secret can no longer be combined with a configured
// key, and an explicit empty pair can no longer be filled in from the environment.
func TestCloudCredentialsAreResolvedOnceForBothHalves(t *testing.T) {
	for _, setting := range irisSettings {
		t.Setenv(setting.env, "")
	}
	t.Setenv("REDISCLOUD_ACCESS_KEY", "environment-key")
	t.Setenv("REDISCLOUD_SECRET_KEY", "environment-secret")

	t.Run("environment pair is used when the block sets neither", func(t *testing.T) {
		results := configureBothHalves(t, map[string]string{})
		assert.Empty(t, results["framework"].failure)
		assert.Empty(t, results["sdk"].failure)
		assert.Equal(t, "environment-key", results["framework"].headers.Get("X-Api-Key"))
		assert.Equal(t, "environment-secret", results["framework"].headers.Get("X-Api-Secret-Key"))
	})
	t.Run("configured pair replaces the environment", func(t *testing.T) {
		results := configureBothHalves(t, map[string]string{"api_key": "configured-key", "secret_key": "configured-secret"})
		assert.Empty(t, results["framework"].failure)
		assert.Empty(t, results["sdk"].failure)
		assert.Equal(t, "configured-key", results["framework"].headers.Get("X-Api-Key"))
		assert.Equal(t, "configured-secret", results["framework"].headers.Get("X-Api-Secret-Key"))
	})
	t.Run("explicit empty pair is not filled in from the environment", func(t *testing.T) {
		results := configureBothHalves(t, map[string]string{"api_key": "", "secret_key": ""})
		for half, result := range results {
			assert.Contains(t, result.failure, "bearer token", half)
		}
	})
	t.Run("configured key with an explicit empty secret is a partial pair", func(t *testing.T) {
		results := configureBothHalves(t, map[string]string{"api_key": "configured-key", "secret_key": ""})
		for half, result := range results {
			assert.Contains(t, result.failure, "api_key and secret_key must be provided together", half)
		}
	})
	t.Run("explicit empty key with a configured secret is a partial pair", func(t *testing.T) {
		results := configureBothHalves(t, map[string]string{"api_key": "", "secret_key": "configured-secret"})
		for half, result := range results {
			assert.Contains(t, result.failure, "api_key and secret_key must be provided together", half)
		}
	})
}

// Iris-only configurations may leave the Cloud credentials out, so a configuration
// that also uses Cloud resources cannot be rejected when the provider is
// configured. The Cloud call itself must fail with a clear error, before anything
// is sent, instead of sending empty authentication headers.
func TestCloudCallsWithoutCredentialsFailBeforeTheRequest(t *testing.T) {
	for _, setting := range irisSettings {
		t.Setenv(setting.env, "")
	}
	t.Setenv("REDISCLOUD_ACCESS_KEY", "")
	t.Setenv("REDISCLOUD_SECRET_KEY", "")
	requests := 0
	cloud := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(cloud.Close)

	results := configureBothHalves(t, map[string]string{"url": cloud.URL, "iris_agent_memory_token": "bearer", "iris_identity_token": "bearer"})
	for half, result := range results {
		require.Empty(t, result.failure, half)
		_, err := result.api.Client.Account.ListPaymentMethods(context.Background())
		require.ErrorIs(t, err, client.ErrMissingCloudCredentials, half)
		assert.ErrorContains(t, err, "REDISCLOUD_ACCESS_KEY", half)
	}
	assert.Zero(t, requests, "no Cloud request may be sent without credentials")
}
