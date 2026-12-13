package pro_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/envchecks"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/utils"
)

// TestAccDataSourceRedisCloudProSubscriptions_basic creates one Pro subscription and
// verifies exact, prefix regular expression, match-all, omitted, OR-ed, and
// non-matching filters.
func TestAccDataSourceRedisCloudProSubscriptions_basic(t *testing.T) {
	resourceTags, resourceTagsCheck := envchecks.BYOCResourceTagsValueAndCheck()
	namePrefix := utils.RandomWithPrefix()
	name := namePrefix + "-subscription"
	const exactDataSourceName = "data.rediscloud_subscriptions.exact"
	const prefixRegexDataSourceName = "data.rediscloud_subscriptions.prefix_regex"
	const anyFilterDataSourceName = "data.rediscloud_subscriptions.any_filter"
	const nonMatchingDataSourceName = "data.rediscloud_subscriptions.non_matching"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 envchecks.ComposePreChecks(t, resourceTagsCheck, envchecks.RedisCloudCheck),
		ProtoV5ProviderFactories: testhelpers.ProtoV5ProviderFactories(),
		CheckDestroy:             testhelpers.CheckProSubscriptionDestroy,
		Steps: []resource.TestStep{
			{
				ConfigFile: config.StaticFile("testdata/pro_subscriptions_data_source.tf"),
				ConfigVariables: config.Variables{
					"subscription_name": config.StringVariable(name),
					"name_prefix":       config.StringVariable(namePrefix),
					"team":              config.StringVariable(resourceTags.Team),
					"owner":             config.StringVariable(resourceTags.Owner),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(exactDataSourceName, "subscriptions.#", "1"),
					resource.TestCheckResourceAttr(exactDataSourceName, "subscriptions.0.name", name),
					resource.TestCheckResourceAttrSet(exactDataSourceName, "subscriptions.0.id"),
					resource.TestCheckResourceAttr(exactDataSourceName, "subscriptions.0.payment_method", "credit-card"),
					resource.TestCheckResourceAttrSet(exactDataSourceName, "subscriptions.0.payment_method_id"),
					resource.TestCheckResourceAttr(exactDataSourceName, "subscriptions.0.memory_storage", "ram"),
					// No database is created, so the subscription reports zero databases and
					// has no Prometheus endpoint.
					resource.TestCheckResourceAttr(exactDataSourceName, "subscriptions.0.number_of_databases", "0"),
					resource.TestCheckResourceAttr(exactDataSourceName, "subscriptions.0.prometheus_endpoint", ""),
					resource.TestCheckResourceAttr(exactDataSourceName, "subscriptions.0.status", "active"),
					resource.TestCheckResourceAttr(exactDataSourceName, "subscriptions.0.public_endpoint_access", "true"),
					resource.TestCheckResourceAttr(exactDataSourceName, "subscriptions.0.customer_managed_key_enabled", "false"),
					resource.TestCheckResourceAttr(exactDataSourceName, "subscriptions.0.cloud_provider.0.provider", "AWS"),
					resource.TestCheckResourceAttr(exactDataSourceName, "subscriptions.0.cloud_provider.0.cloud_account_id", "1"),
					resource.TestCheckResourceAttr(exactDataSourceName, "subscriptions.0.cloud_provider.0.region.0.region", "eu-west-1"),
					resource.TestCheckResourceAttr(exactDataSourceName, "subscriptions.0.cloud_provider.0.region.0.networks.0.networking_deployment_cidr", "10.0.0.0/24"),
					// maintenance_windows and pricing are intentionally not in the list data source
					resource.TestCheckNoResourceAttr(exactDataSourceName, "subscriptions.0.maintenance_windows.#"),
					resource.TestCheckNoResourceAttr(exactDataSourceName, "subscriptions.0.pricing.#"),
					resource.TestCheckResourceAttr(prefixRegexDataSourceName, "subscriptions.#", "1"),
					resource.TestCheckResourceAttr(prefixRegexDataSourceName, "subscriptions.0.name", name),
					resource.TestCheckResourceAttr(anyFilterDataSourceName, "subscriptions.#", "1"),
					resource.TestCheckResourceAttr(anyFilterDataSourceName, "subscriptions.0.name", name),
					resource.TestCheckOutput("match_all_and_unfiltered_match", "true"),
					resource.TestCheckOutput("match_all_contains_created_subscription", "true"),
					resource.TestCheckResourceAttr(nonMatchingDataSourceName, "subscriptions.#", "0"),
				),
			},
		},
	})
}

// TestAccDataSourceRedisCloudProSubscriptions_emptyWhenNoMatch verifies the list data
// source returns an empty list instead of an error when the name pattern matches nothing. It
// creates no infrastructure, so it is cheap and needs only Redis Cloud credentials.
func TestAccDataSourceRedisCloudProSubscriptions_emptyWhenNoMatch(t *testing.T) {
	name := utils.RandomWithPrefix()
	const dataSourceName = "data.rediscloud_subscriptions.example"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 envchecks.ComposePreChecks(t, envchecks.RedisCloudCheck),
		ProtoV5ProviderFactories: testhelpers.ProtoV5ProviderFactories(),
		Steps: []resource.TestStep{
			{
				ConfigFile: config.StaticFile("testdata/pro_subscriptions_data_source_empty.tf"),
				ConfigVariables: config.Variables{
					"name_pattern": config.StringVariable(name),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(dataSourceName, "subscriptions.#", "0"),
				),
			},
		},
	})
}
