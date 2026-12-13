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

func TestUnitDataSourceRedisCloudProSubscriptions_filtersByNamePattern(t *testing.T) {
	fake := testhelpers.NewFakeAPI()
	fake.Handle("GET /subscriptions", func(_ *http.Request) (any, error) {
		return map[string]any{
			"subscriptions": []*subscriptions.Subscription{
				{
					ID:             redis.Int(40),
					Name:           redis.String("matching-west"),
					DeploymentType: redis.String(subscriptions.SubscriptionDeploymentTypeSingleRegion),
				},
				{
					ID:             redis.Int(15),
					Name:           redis.String("another-subscription"),
					DeploymentType: redis.String(subscriptions.SubscriptionDeploymentTypeSingleRegion),
				},
				{
					ID:             redis.Int(5),
					Name:           redis.String("matching-active-active"),
					DeploymentType: redis.String(subscriptions.SubscriptionDeploymentTypeActiveActive),
				},
				{
					ID:             redis.Int(10),
					Name:           redis.String("matching-east"),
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
					"subscription_name_pattern": config.StringVariable("^matching-.*$"),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(proSubscriptionsDataSourceName, "subscriptions.#", "2"),
					resource.TestCheckResourceAttr(proSubscriptionsDataSourceName, "subscriptions.0.id", "10"),
					resource.TestCheckResourceAttr(proSubscriptionsDataSourceName, "subscriptions.0.name", "matching-east"),
					resource.TestCheckResourceAttr(proSubscriptionsDataSourceName, "subscriptions.1.id", "40"),
					resource.TestCheckResourceAttr(proSubscriptionsDataSourceName, "subscriptions.1.name", "matching-west"),
				),
			},
		},
	})
}

func TestUnitDataSourceRedisCloudProSubscriptions_filtersByAnyAlternative(t *testing.T) {
	fake := testhelpers.NewFakeAPI()
	fake.Handle("GET /subscriptions", func(_ *http.Request) (any, error) {
		return map[string]any{
			"subscriptions": []*subscriptions.Subscription{
				{
					ID:             redis.Int(40),
					Name:           redis.String("matching-west"),
					DeploymentType: redis.String(subscriptions.SubscriptionDeploymentTypeSingleRegion),
				},
				{
					ID:             redis.Int(15),
					Name:           redis.String("exact-subscription"),
					DeploymentType: redis.String(subscriptions.SubscriptionDeploymentTypeSingleRegion),
				},
				{
					ID:             redis.Int(5),
					Name:           redis.String("matching-active-active"),
					DeploymentType: redis.String(subscriptions.SubscriptionDeploymentTypeActiveActive),
				},
				{
					ID:             redis.Int(10),
					Name:           redis.String("not-matching"),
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
				ConfigFile: config.StaticFile("testdata/unit/pro_subscriptions_or_filters.tf"),
				ConfigVariables: config.Variables{
					"subscription_name":         config.StringVariable("exact-subscription"),
					"subscription_name_pattern": config.StringVariable("^matching-.*$"),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(proSubscriptionsDataSourceName, "subscriptions.#", "2"),
					resource.TestCheckResourceAttr(proSubscriptionsDataSourceName, "subscriptions.0.id", "15"),
					resource.TestCheckResourceAttr(proSubscriptionsDataSourceName, "subscriptions.0.name", "exact-subscription"),
					resource.TestCheckResourceAttr(proSubscriptionsDataSourceName, "subscriptions.1.id", "40"),
					resource.TestCheckResourceAttr(proSubscriptionsDataSourceName, "subscriptions.1.name", "matching-west"),
				),
			},
		},
	})
}

func TestUnitDataSourceRedisCloudProSubscriptions_rejectsEmptyNamePattern(t *testing.T) {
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
					"subscription_name_pattern": config.StringVariable(""),
				},
				ExpectError: regexp.MustCompile("string length must be at least 1"),
			},
		},
	})
}

func TestUnitDataSourceRedisCloudProSubscriptions_rejectsInvalidNamePattern(t *testing.T) {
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
					"subscription_name_pattern": config.StringVariable("*"),
				},
				ExpectError: regexp.MustCompile("Invalid subscription name regular expression"),
			},
		},
	})
}

func TestUnitDataSourceRedisCloudProSubscriptions_rejectsConflictingFilterAttributes(t *testing.T) {
	fake := testhelpers.NewFakeAPI()

	resource.UnitTest(t, resource.TestCase{
		ProtoV5ProviderFactories: testhelpers.FrameworkDataSourceProviderFactories(
			testhelpers.NewAPIClient(t, fake),
			pro.NewProSubscriptionsDataSource,
		),
		Steps: []resource.TestStep{
			{
				Config: `
data "test_subscriptions" "example" {
  filters {
    name         = "exact-subscription"
    name_pattern = "^exact-.*$"
  }
}
`,
				ExpectError: regexp.MustCompile(`2 attributes specified when one \(and only one\)`),
			},
		},
	})
}

func TestUnitDataSourceRedisCloudProSubscriptions_rejectsEmptyFilterBlock(t *testing.T) {
	fake := testhelpers.NewFakeAPI()

	resource.UnitTest(t, resource.TestCase{
		ProtoV5ProviderFactories: testhelpers.FrameworkDataSourceProviderFactories(
			testhelpers.NewAPIClient(t, fake),
			pro.NewProSubscriptionsDataSource,
		),
		Steps: []resource.TestStep{
			{
				Config: `
data "test_subscriptions" "example" {
  filters {}
}
`,
				ExpectError: regexp.MustCompile(`No attribute specified when one \(and only one\)`),
			},
		},
	})
}
