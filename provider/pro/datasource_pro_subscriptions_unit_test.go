package pro_test

import (
	"net/http"
	"regexp"
	"testing"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/RedisLabs/rediscloud-go-api/service/subscriptions"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/pro"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
)

const proSubscriptionsDataSourceName = "data.test_subscriptions.example"

func TestUnitDataSourceRedisCloudProSubscriptions_unfiltered(t *testing.T) {
	fake := testhelpers.NewFakeAPI()
	fake.Handle("GET /subscriptions", func(_ *http.Request) (any, error) {
		return map[string]any{
			"subscriptions": []*subscriptions.Subscription{
				{
					ID:             redis.Int(30),
					Name:           redis.String("third-pro-subscription"),
					DeploymentType: redis.String(subscriptions.SubscriptionDeploymentTypeSingleRegion),
				},
				{
					ID:             redis.Int(5),
					Name:           redis.String("active-active-subscription"),
					DeploymentType: redis.String(subscriptions.SubscriptionDeploymentTypeActiveActive),
				},
				{
					ID:             redis.Int(10),
					Name:           redis.String("first-pro-subscription"),
					DeploymentType: redis.String(subscriptions.SubscriptionDeploymentTypeSingleRegion),
				},
				{
					ID:             redis.Int(20),
					Name:           redis.String("second-pro-subscription"),
					DeploymentType: redis.String(subscriptions.SubscriptionDeploymentTypeSingleRegion),
				},
			},
		}, nil
	})

	resource.UnitTest(t, resource.TestCase{
		ProtoV5ProviderFactories: testhelpers.FrameworkDataSourceProviderFactories(
			testhelpers.NewAPIClient(t, fake),
			pro.NewProSubscriptionsDataSource,
		),
		Steps: []resource.TestStep{
			{
				ConfigFile: config.StaticFile("testdata/unit/pro_subscriptions_unfiltered.tf"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(proSubscriptionsDataSourceName, "subscriptions.#", "3"),
					resource.TestCheckResourceAttr(proSubscriptionsDataSourceName, "subscriptions.0.id", "10"),
					resource.TestCheckResourceAttr(proSubscriptionsDataSourceName, "subscriptions.0.name", "first-pro-subscription"),
					resource.TestCheckResourceAttr(proSubscriptionsDataSourceName, "subscriptions.1.id", "20"),
					resource.TestCheckResourceAttr(proSubscriptionsDataSourceName, "subscriptions.1.name", "second-pro-subscription"),
					resource.TestCheckResourceAttr(proSubscriptionsDataSourceName, "subscriptions.2.id", "30"),
					resource.TestCheckResourceAttr(proSubscriptionsDataSourceName, "subscriptions.2.name", "third-pro-subscription"),
				),
			},
		},
	})
}

func TestUnitDataSourceRedisCloudProSubscriptions_filtered(t *testing.T) {
	fake := testhelpers.NewFakeAPI()
	fake.Handle("GET /subscriptions", func(_ *http.Request) (any, error) {
		return map[string]any{
			"subscriptions": []*subscriptions.Subscription{
				{
					ID:             redis.Int(40),
					Name:           redis.String("matching-subscription"),
					DeploymentType: redis.String(subscriptions.SubscriptionDeploymentTypeSingleRegion),
				},
				{
					ID:             redis.Int(15),
					Name:           redis.String("another-subscription"),
					DeploymentType: redis.String(subscriptions.SubscriptionDeploymentTypeSingleRegion),
				},
				{
					ID:             redis.Int(5),
					Name:           redis.String("matching-subscription"),
					DeploymentType: redis.String(subscriptions.SubscriptionDeploymentTypeActiveActive),
				},
				{
					ID:             redis.Int(10),
					Name:           redis.String("matching-subscription"),
					DeploymentType: redis.String(subscriptions.SubscriptionDeploymentTypeSingleRegion),
				},
			},
		}, nil
	})

	resource.UnitTest(t, resource.TestCase{
		ProtoV5ProviderFactories: testhelpers.FrameworkDataSourceProviderFactories(
			testhelpers.NewAPIClient(t, fake),
			pro.NewProSubscriptionsDataSource,
		),
		Steps: []resource.TestStep{
			{
				ConfigFile: config.StaticFile("testdata/unit/pro_subscriptions_filtered.tf"),
				ConfigVariables: config.Variables{
					"subscription_name": config.StringVariable("matching-subscription"),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(proSubscriptionsDataSourceName, "subscriptions.#", "2"),
					resource.TestCheckResourceAttr(proSubscriptionsDataSourceName, "subscriptions.0.id", "10"),
					resource.TestCheckResourceAttr(proSubscriptionsDataSourceName, "subscriptions.0.name", "matching-subscription"),
					resource.TestCheckResourceAttr(proSubscriptionsDataSourceName, "subscriptions.1.id", "40"),
					resource.TestCheckResourceAttr(proSubscriptionsDataSourceName, "subscriptions.1.name", "matching-subscription"),
				),
			},
		},
	})
}

func TestUnitDataSourceRedisCloudProSubscriptions_rejectsEmptyNameFilter(t *testing.T) {
	fake := testhelpers.NewFakeAPI()

	resource.UnitTest(t, resource.TestCase{
		ProtoV5ProviderFactories: testhelpers.FrameworkDataSourceProviderFactories(
			testhelpers.NewAPIClient(t, fake),
			pro.NewProSubscriptionsDataSource,
		),
		Steps: []resource.TestStep{
			{
				ConfigFile: config.StaticFile("testdata/unit/pro_subscriptions_filtered.tf"),
				ConfigVariables: config.Variables{
					"subscription_name": config.StringVariable(""),
				},
				ExpectError: regexp.MustCompile("string length must be at least 1"),
			},
		},
	})
}
