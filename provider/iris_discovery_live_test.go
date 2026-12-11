package provider

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Checks against a live environment that a provider configured with Cloud credentials alone finds
// the Iris gateway of the account itself, and that both services answer through it. It creates
// nothing, so it needs no database or store.
//
// The lookup goes to REDISULTRA_URL, or else to the host of REDISULTRA_IRIS_URL, which names a
// gateway of the same deployment and so serves the global API too. It is never the default host,
// which would send the keys of a test environment to production.
func TestAccResourceIrisGateway_Discovery(t *testing.T) {
	if os.Getenv("TF_ACC") != "1" {
		t.Skip("live acceptance requires TF_ACC=1")
	}
	apiKey, secretKey := os.Getenv("REDISCLOUD_ACCESS_KEY"), os.Getenv("REDISCLOUD_SECRET_KEY")
	ultraURL := os.Getenv("REDISULTRA_URL")
	if gateway, err := url.Parse(os.Getenv("REDISULTRA_IRIS_URL")); ultraURL == "" && err == nil && gateway.Host != "" {
		ultraURL = gateway.Scheme + "://" + gateway.Host
	}
	if apiKey == "" || secretKey == "" || ultraURL == "" {
		t.Skip("requires REDISCLOUD_ACCESS_KEY, REDISCLOUD_SECRET_KEY and REDISULTRA_URL or REDISULTRA_IRIS_URL")
	}
	// Discovery only applies when no gateway and no bearer token are configured.
	for _, name := range []string{"REDISULTRA_IRIS_URL", "REDISCLOUD_IRIS_AGENT_MEMORY_TOKEN", "REDISCLOUD_IRIS_IDENTITY_TOKEN"} {
		t.Setenv(name, "")
	}

	services, err := irisClients(map[string]string{"api_key": apiKey, "secret_key": secretKey, "ultra_url": ultraURL}, "test")
	require.NoError(t, err)
	require.Len(t, services, 2)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var stores, keys map[string]any
	require.NoError(t, services["agent-memory"].Do(ctx, http.MethodGet, "/v1/iris/agent-memory/stores", nil, nil, &stores), "Agent Memory through the discovered gateway")
	require.NoError(t, services["identity"].Do(ctx, http.MethodGet, "/api-keys", nil, nil, &keys), "Identity Service through the discovered gateway")
}
