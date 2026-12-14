package privatelink_test

import (
	"net/http"
	"testing"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	pl "github.com/RedisLabs/rediscloud-go-api/service/privatelink"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/require"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
)

// The API can omit the IDs used to look up a PrivateLink. Read must retain those
// configured IDs and refresh principals from the response, including an empty list.
func TestDataSourceActiveActivePrivateLinkRead(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name               string
		config             map[string]interface{}
		initialPrincipals  []interface{}
		response           pl.PrivateLink
		wantReadPath       string
		wantID             string
		wantSubscriptionID string
		wantRegionID       int
		wantPrincipals     []interface{}
	}{
		{
			name: "API omits lookup IDs and returns two principals",
			config: map[string]interface{}{
				"subscription_id": "7101",
				"region_id":       1,
			},
			initialPrincipals: []interface{}{},
			response: pl.PrivateLink{
				Status:         redis.String(pl.PrivateLinkStatusActive),
				ShareName:      redis.String("test-share"),
				SubscriptionId: nil,
				RegionId:       nil,
				Principals: []*pl.PrivateLinkPrincipal{
					{
						Principal: redis.String("111111111111"),
						Type:      redis.String(principalTypeAWSAccount),
						Alias:     redis.String("first-account"),
						Status:    redis.String(pl.PrivateLinkPrincipalStatusAssociated),
					},
					{
						Principal: redis.String("222222222222"),
						Type:      redis.String(principalTypeAWSAccount),
						Alias:     redis.String("second-account"),
						Status:    redis.String(pl.PrivateLinkPrincipalStatusAssociated),
					},
				},
			},
			wantReadPath:       "/subscriptions/7101/regions/1/private-link",
			wantID:             "7101/1",
			wantSubscriptionID: "7101",
			wantRegionID:       1,
			wantPrincipals: []interface{}{
				map[string]interface{}{
					"principal":       "111111111111",
					"principal_type":  principalTypeAWSAccount,
					"principal_alias": "first-account",
				},
				map[string]interface{}{
					"principal":       "222222222222",
					"principal_type":  principalTypeAWSAccount,
					"principal_alias": "second-account",
				},
			},
		},
		{
			name: "API returns lookup IDs and an empty principal list clears previous state",
			config: map[string]interface{}{
				"subscription_id": "7102",
				"region_id":       2,
			},
			initialPrincipals: []interface{}{
				map[string]interface{}{
					"principal":       "111111111111",
					"principal_type":  principalTypeAWSAccount,
					"principal_alias": "first-account",
				},
				map[string]interface{}{
					"principal":       "222222222222",
					"principal_type":  principalTypeAWSAccount,
					"principal_alias": "second-account",
				},
			},
			response: pl.PrivateLink{
				Status:         redis.String(pl.PrivateLinkStatusActive),
				ShareName:      redis.String("test-share"),
				SubscriptionId: redis.Int(7102),
				RegionId:       redis.Int(2),
				Principals:     []*pl.PrivateLinkPrincipal{},
			},
			wantReadPath:       "/subscriptions/7102/regions/2/private-link",
			wantID:             "7102/2",
			wantSubscriptionID: "7102",
			wantRegionID:       2,
			wantPrincipals:     []interface{}{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			dataSource := provider.NewSdkProvider("test")().DataSourcesMap["rediscloud_active_active_private_link"]
			require.NotNil(t, dataSource)
			data := schema.TestResourceDataRaw(t, dataSource.Schema, tc.config)
			require.NoError(t, data.Set("principals", tc.initialPrincipals))

			fake := testhelpers.NewFakeAPI()
			readPrivateLink := func(*http.Request) (any, error) {
				return fake.RegisterResourceTask(privateLinkReadCommand, tc.response), nil
			}
			fake.Handle("GET "+tc.wantReadPath, readPrivateLink)

			diagnostics := dataSource.ReadContext(t.Context(), data, testhelpers.NewAPIClient(t, fake))

			require.Empty(t, diagnostics)
			require.Equal(t, tc.wantID, data.Id())
			require.Equal(t, tc.wantSubscriptionID, data.Get("subscription_id"))
			require.Equal(t, tc.wantRegionID, data.Get("region_id"))
			require.Equal(t, tc.wantPrincipals, data.Get("principals"))
		})
	}
}
