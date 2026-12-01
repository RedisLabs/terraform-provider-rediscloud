package privatelink_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	pl "github.com/RedisLabs/rediscloud-go-api/service/privatelink"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/require"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
)

// The SDK does not expose a constant for a failed PrivateLink status.
const privateLinkStatusFailed = "failed"

// Provisioning can fail after the create task succeeds. Report any API error
// detail alongside the readiness failure so the provisioning cause is visible.
func TestPrivateLinkReadinessError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		resourceName    string
		config          map[string]interface{}
		privateLinkPath string
		response        pl.PrivateLink
		wantError       string
	}{
		{
			name:         "PrivateLink/API error detail is reported",
			resourceName: "rediscloud_private_link",
			config: map[string]interface{}{
				"subscription_id": "6101",
				"share_name":      "test-share",
				"principal":       principalTestConfig([]string{"111111111111"}),
			},
			privateLinkPath: "/subscriptions/6101/private-link",
			response: pl.PrivateLink{
				ShareName:    redis.String("test-share"),
				Status:       redis.String(privateLinkStatusFailed),
				ErrorMessage: redis.String("Resource gateway creation denied"),
			},
			wantError: "API error: Resource gateway creation denied",
		},
		{
			name:         "Active-Active PrivateLink/API error detail is reported",
			resourceName: "rediscloud_active_active_private_link",
			config: map[string]interface{}{
				"subscription_id": "6102",
				"region_id":       1,
				"share_name":      "test-share",
				"principal":       principalTestConfig([]string{"111111111111"}),
			},
			privateLinkPath: "/subscriptions/6102/regions/1/private-link",
			response: pl.PrivateLink{
				ShareName:    redis.String("test-share"),
				Status:       redis.String(privateLinkStatusFailed),
				ErrorMessage: redis.String("Resource gateway creation denied"),
			},
			wantError: "API error: Resource gateway creation denied",
		},
		{
			name:         "PrivateLink/missing API error detail preserves readiness failure",
			resourceName: "rediscloud_private_link",
			config: map[string]interface{}{
				"subscription_id": "6103",
				"share_name":      "test-share",
				"principal":       principalTestConfig([]string{"111111111111"}),
			},
			privateLinkPath: "/subscriptions/6103/private-link",
			response: pl.PrivateLink{
				ShareName:    redis.String("test-share"),
				Status:       redis.String(privateLinkStatusFailed),
				ErrorMessage: nil,
			},
			wantError: "unexpected state 'failed', wanted target 'active'. last error: %!s(<nil>)",
		},
		{
			name:         "Active-Active PrivateLink/missing API error detail preserves readiness failure",
			resourceName: "rediscloud_active_active_private_link",
			config: map[string]interface{}{
				"subscription_id": "6104",
				"region_id":       1,
				"share_name":      "test-share",
				"principal":       principalTestConfig([]string{"111111111111"}),
			},
			privateLinkPath: "/subscriptions/6104/regions/1/private-link",
			response: pl.PrivateLink{
				ShareName:    redis.String("test-share"),
				Status:       redis.String(privateLinkStatusFailed),
				ErrorMessage: nil,
			},
			wantError: "unexpected state 'failed', wanted target 'active'. last error: %!s(<nil>)",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			resource := provider.NewSdkProvider("test")().ResourcesMap[tc.resourceName]
			require.NotNil(t, resource)
			data := schema.TestResourceDataRaw(t, resource.Schema, tc.config)
			fake := newPrivateLinkReadinessAPI(tc.privateLinkPath, tc.response)
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()

			diagnostics := resource.CreateContext(ctx, data, testhelpers.NewAPIClient(t, fake))

			require.True(t, diagnostics.HasError(), "%v", diagnostics)
			require.Len(t, diagnostics, 1)
			require.Contains(t, diagnostics[0].Summary, "unexpected state 'failed', wanted target 'active'")
			require.Contains(t, diagnostics[0].Summary, tc.wantError)
		})
	}
}

// newPrivateLinkReadinessAPI completes the create task successfully and returns
// link from subsequent reads so the test isolates a readiness failure.
func newPrivateLinkReadinessAPI(path string, link pl.PrivateLink) *testhelpers.FakeAPI {
	fake := testhelpers.NewFakeAPI()
	createPrivateLink := func(*http.Request) (any, error) {
		return fake.RegisterTask(privateLinkCreateCommand, 1), nil
	}
	readPrivateLink := func(*http.Request) (any, error) {
		return fake.RegisterResourceTask(privateLinkReadCommand, link), nil
	}
	fake.Handle("POST "+path, createPrivateLink)
	fake.Handle("GET "+path, readPrivateLink)
	return fake
}
