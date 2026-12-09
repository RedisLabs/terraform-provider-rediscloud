package provider_test

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/RedisLabs/rediscloud-go-api/service/databases"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/envchecks"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/pro"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/utils"
)

// Run this test with Custom hashing enabled. The test covers Standard and Custom
// regex creation and Standard-to-Custom updates. CI provisions one account per test
// group with shared feature-flag settings. OSS-default scenarios are excluded because
// enabling that account default would also change unrelated tests in the group and that
// might have undesired/unforeseen effects on other tests.
// Terraform unit tests cover those scenarios against a fake API.
func TestAccResourceRedisCloudProDatabase_HashingPolicy(t *testing.T) {
	subscriptionName := testRandomWithPrefix()
	// Legacy state checks use dotted count indexes. Plan checks use bracketed indexes.
	const standardDatabase = "rediscloud_subscription_database.standard.0"
	const customDatabase = "rediscloud_subscription_database.custom.0"
	const subscription = "rediscloud_subscription.example"
	const fixture = "./pro/testdata/pro_database_hashing_policy.tf"

	standardRules := config.ListVariable(
		config.StringVariable(`.*\{(?<tag>.*)\}.*`),
		config.StringVariable(`(?<tag>.*)`),
	)
	customRules := config.ListVariable(
		config.StringVariable(`^order:(?<tag>[0-9]+):.*$`),
		config.StringVariable(`(?<tag>.*)`),
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 envchecks.ComposePreChecks(t, envchecks.RedisCloudCheck),
		ProtoV5ProviderFactories: testhelpers.ProtoV5ProviderFactories(),
		CheckDestroy:             testhelpers.CheckProSubscriptionDestroy,
		Steps: []resource.TestStep{
			{
				ConfigFile: config.StaticFile(fixture),
				ConfigVariables: config.Variables{
					"subscription_name": config.StringVariable(subscriptionName),
					"create_databases":  config.BoolVariable(true),
					"standard_rules":    standardRules,
					"custom_rules":      customRules,
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(standardDatabase, "hashing_policy.#", "2"),
					resource.TestCheckResourceAttr(standardDatabase, "hashing_policy.0", `.*\{(?<tag>.*)\}.*`),
					resource.TestCheckResourceAttr(standardDatabase, "hashing_policy.1", `(?<tag>.*)`),
					testAccCheckProDatabaseHashingPolicy(t, standardDatabase, databases.HashingPolicyStandard),
					resource.TestCheckResourceAttr(customDatabase, "hashing_policy.#", "2"),
					resource.TestCheckResourceAttr(customDatabase, "hashing_policy.0", `^order:(?<tag>[0-9]+):.*$`),
					resource.TestCheckResourceAttr(customDatabase, "hashing_policy.1", `(?<tag>.*)`),
					testAccCheckProDatabaseHashingPolicy(t, customDatabase, databases.HashingPolicyCustom),
				),
			},
			{
				ConfigFile: config.StaticFile(fixture),
				ConfigVariables: config.Variables{
					"subscription_name": config.StringVariable(subscriptionName),
					"create_databases":  config.BoolVariable(true),
					"standard_rules":    customRules,
					"custom_rules":      customRules,
				},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("rediscloud_subscription_database.standard[0]", plancheck.ResourceActionUpdate),
						plancheck.ExpectResourceAction("rediscloud_subscription_database.custom[0]", plancheck.ResourceActionNoop),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(standardDatabase, "hashing_policy.#", "2"),
					resource.TestCheckResourceAttr(standardDatabase, "hashing_policy.0", `^order:(?<tag>[0-9]+):.*$`),
					resource.TestCheckResourceAttr(standardDatabase, "hashing_policy.1", `(?<tag>.*)`),
					testAccCheckProDatabaseHashingPolicy(t, standardDatabase, databases.HashingPolicyCustom),
					testAccCheckProDatabaseHashingPolicy(t, customDatabase, databases.HashingPolicyCustom),
				),
			},
			{
				ConfigFile: config.StaticFile(fixture),
				ConfigVariables: config.Variables{
					"subscription_name": config.StringVariable(subscriptionName),
					"create_databases":  config.BoolVariable(false),
					"standard_rules":    customRules,
					"custom_rules":      customRules,
				},
				Check: resource.TestCheckResourceAttrWith(subscription, "id", func(id string) error {
					subscriptionID, err := strconv.Atoi(id)
					if err != nil {
						return err
					}
					return utils.CheckNoDatabasesForSubscription(t.Context(), subscriptionID)
				}),
			},
		},
	})
}

func testAccCheckProDatabaseHashingPolicy(t *testing.T, resourceName, expected string) resource.TestCheckFunc {
	t.Helper()
	return func(state *terraform.State) error {
		databaseState, exists := state.RootModule().Resources[resourceName]
		if !exists || databaseState.Primary == nil {
			return fmt.Errorf("database resource not found: %s", resourceName)
		}
		subscriptionID, databaseID, err := pro.ToDatabaseId(databaseState.Primary.ID)
		if err != nil {
			return err
		}
		apiClient, err := client.GetTestClient()
		if err != nil {
			return err
		}
		database, err := apiClient.Client.Database.Get(t.Context(), subscriptionID, databaseID)
		if err != nil {
			return err
		}
		if database.Clustering == nil || database.Clustering.HashingPolicy == nil {
			return fmt.Errorf("database %s has no hashing policy in its API response", databaseState.Primary.ID)
		}
		if actual := redis.StringValue(database.Clustering.HashingPolicy); actual != expected {
			return fmt.Errorf("database %s reports hashing policy %q, expected %q", databaseState.Primary.ID, actual, expected)
		}
		return nil
	}
}
