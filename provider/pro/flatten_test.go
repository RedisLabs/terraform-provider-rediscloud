package pro_test

import (
	"net/http"
	"testing"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/RedisLabs/rediscloud-go-api/service/subscriptions"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/pro"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
)

func TestFlattenCloudDetails_WithResourceTags(t *testing.T) {
	details := []*subscriptions.CloudDetail{
		{
			Provider:       redis.String("AWS"),
			CloudAccountID: redis.Int(2),
			ResourceTags: []*subscriptions.ResourceTag{
				{Key: redis.String("environment"), Value: redis.String("production")},
				{Key: redis.String("team"), Value: redis.String("platform")},
			},
		},
	}

	flattened := pro.FlattenCloudDetails(details, true)

	assert.Len(t, flattened, 1)
	tags, ok := flattened[0]["resource_tags"].(map[string]string)
	assert.True(t, ok, "resource_tags should be a map[string]string")
	assert.Equal(t, map[string]string{
		"environment": "production",
		"team":        "platform",
	}, tags)
}

func TestFlattenCloudDetails_ResourceTagsNil(t *testing.T) {
	details := []*subscriptions.CloudDetail{
		{
			Provider:       redis.String("AWS"),
			CloudAccountID: redis.Int(2),
			ResourceTags:   nil,
		},
	}

	flattened := pro.FlattenCloudDetails(details, true)

	assert.Len(t, flattened, 1)
	tags, ok := flattened[0]["resource_tags"].(map[string]string)
	assert.True(t, ok, "resource_tags should be a non-nil map[string]string even when API returns nil")
	assert.Empty(t, tags)
}

func TestFlattenCloudDetails_ResourceTagsEmpty(t *testing.T) {
	details := []*subscriptions.CloudDetail{
		{
			Provider:       redis.String("AWS"),
			CloudAccountID: redis.Int(2),
			ResourceTags:   []*subscriptions.ResourceTag{},
		},
	}

	flattened := pro.FlattenCloudDetails(details, true)

	assert.Len(t, flattened, 1)
	tags, ok := flattened[0]["resource_tags"].(map[string]string)
	assert.True(t, ok)
	assert.Empty(t, tags)
}

// TestFlattenCloudDetails_DataSourceIncludesTags verifies the data source flatten
// path (isResource=false) also exposes resource_tags, since the data source schema
// declares it as Computed.
func TestFlattenCloudDetails_DataSourceIncludesTags(t *testing.T) {
	details := []*subscriptions.CloudDetail{
		{
			Provider:       redis.String("AWS"),
			CloudAccountID: redis.Int(2),
			ResourceTags: []*subscriptions.ResourceTag{
				{Key: redis.String("environment"), Value: redis.String("staging")},
			},
		},
	}

	flattened := pro.FlattenCloudDetails(details, false)

	assert.Len(t, flattened, 1)
	assert.Equal(t, map[string]string{"environment": "staging"}, flattened[0]["resource_tags"])
}

func TestProSubscriptionReadRetriesCIDRAllowlist(t *testing.T) {
	fake := testhelpers.NewFakeAPI()
	fake.Handle("GET /subscriptions/123", func(*http.Request) (any, error) {
		return &subscriptions.Subscription{
			Status:       redis.String(subscriptions.SubscriptionStatusPending),
			CloudDetails: []*subscriptions.CloudDetail{{Provider: redis.String("AWS"), CloudAccountID: redis.Int(2)}},
		}, nil
	})
	reads := 0
	fake.Handle("GET /subscriptions/123/cidr", func(*http.Request) (any, error) {
		reads++
		if reads == 1 {
			return nil, testhelpers.StatusError{Code: http.StatusInternalServerError}
		}
		return fake.RegisterResourceTask("cidrAllowlistGetRequest", &subscriptions.CIDRAllowlist{
			CIDRIPs: []*string{redis.String("192.0.2.0/24")},
		}), nil
	})
	resource := pro.ResourceRedisCloudProSubscription()
	data := schema.TestResourceDataRaw(t, resource.Schema, nil)
	data.SetId("123")
	diags := resource.ReadContext(t.Context(), data, testhelpers.NewAPIClient(t, fake))
	require.False(t, diags.HasError(), "%v", diags)
	require.Equal(t, 2, reads)
	require.True(t, data.Get("allowlist.0.cidrs").(*schema.Set).Contains("192.0.2.0/24"))
}
