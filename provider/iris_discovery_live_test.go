package provider

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
)

// Checks against a live environment that a provider configured with Cloud credentials alone finds
// the Iris gateway of the account itself, and that both services answer through it. It creates
// nothing, so it needs no database or store.
//
// The home endpoint comes from the Account Metadata Service, which answers 404 account-not-registered
// for an account it has not onboarded, such as the throwaway account of a pull-request run. Such an
// account has no gateway to find, so the test is skipped for it instead of failing.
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
	err = services["agent-memory"].Do(ctx, http.MethodGet, "/v1/iris/agent-memory/stores", nil, nil, &stores)
	if accountNotRegistered(err) {
		t.Skipf("the account is not registered in the Account Metadata Service, so it has no gateway to find: %v", err)
	}
	require.NoError(t, err, "Agent Memory through the discovered gateway")
	require.NoError(t, services["identity"].Do(ctx, http.MethodGet, "/api-keys", nil, nil, &keys), "Identity Service through the discovered gateway")
}

// accountNotRegistered reports whether err is the answer of the home endpoint lookup, and not of a
// request to a service, that the Account Metadata Service has no record of the account.
func accountNotRegistered(err error) bool {
	var problem *client.IrisHTTPError
	return errors.As(err, &problem) && problem.StatusCode == http.StatusNotFound && problem.Code == "account-not-registered" &&
		strings.Contains(err.Error(), "find the Iris gateway")
}

func TestUnregisteredAccountIsRecognisedOnlyForTheLookup(t *testing.T) {
	unregistered := &client.IrisHTTPError{StatusCode: http.StatusNotFound, Code: "account-not-registered"}
	lookup := func(cause error) error {
		return fmt.Errorf("find the Iris gateway: look up the home endpoint of the account at https://example.com: %w (set iris_url to use a gateway directly)", cause)
	}
	require.True(t, accountNotRegistered(lookup(unregistered)))
	require.False(t, accountNotRegistered(nil))
	require.False(t, accountNotRegistered(unregistered), "a service answering with that code is not the lookup")
	require.False(t, accountNotRegistered(lookup(&client.IrisHTTPError{StatusCode: http.StatusNotFound, Code: "resource-not-found"})))
	require.False(t, accountNotRegistered(lookup(&client.IrisHTTPError{StatusCode: http.StatusUnauthorized, Code: "account-not-registered"})))
	require.False(t, accountNotRegistered(lookup(errors.New("connection refused"))))
}
