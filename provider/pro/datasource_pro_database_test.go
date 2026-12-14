package pro_test

import (
	"errors"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/envchecks"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/utils"
)

func TestAccDataSourceRedisCloudProDatabase_basic(t *testing.T) {
	resourceTags, resourceTagsCheck := envchecks.BYOCResourceTagsValueAndCheck()
	cloudAccountName, cloudAccountCheck := envchecks.AWSBYOCValueAndCheck()
	subscriptionName := utils.RandomWithPrefix()
	password := acctest.RandString(20)

	const dataSourceById = "data.rediscloud_database.example-by-id"
	const dataSourceByName = "data.rediscloud_database.example-by-name"

	statusCount := regexp.MustCompile("^[01]$")
	checkDataSource := func(name string) resource.TestCheckFunc {
		return resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttrPair(name, "subscription_id", "rediscloud_subscription.example", "id"),
			resource.TestCheckResourceAttrPair(name, "db_id", "rediscloud_subscription_database.example", "db_id"),
			resource.TestCheckResourceAttrPair(name, "id", "rediscloud_subscription_database.example", "id"),
			resource.TestCheckResourceAttr(name, "name", "tf-database"),
			resource.TestCheckResourceAttr(name, "protocol", "redis"),
			resource.TestCheckResourceAttr(name, "region", "eu-west-1"),
			resource.TestCheckResourceAttr(name, "memory_limit_in_gb", "1"),
			resource.TestCheckResourceAttrSet(name, "dataset_size_in_gb"),
			resource.TestCheckResourceAttrPair(name, "redis_version", "rediscloud_subscription_database.example", "redis_version_actual"),
			resource.TestCheckResourceAttr(name, "support_oss_cluster_api", "true"),
			resource.TestCheckResourceAttr(name, "resp_version", "resp3"),
			resource.TestCheckResourceAttr(name, "data_persistence", "none"),
			resource.TestCheckResourceAttr(name, "data_eviction", "volatile-lru"),
			resource.TestCheckResourceAttr(name, "replication", "false"),
			resource.TestCheckResourceAttr(name, "replica_of.#", "0"),
			resource.TestCheckResourceAttr(name, "hashing_policy.#", "0"),
			resource.TestMatchResourceAttr(name, "latest_backup_status.#", statusCount),
			resource.TestMatchResourceAttr(name, "latest_import_status.#", statusCount),
			resource.TestCheckResourceAttr(name, "throughput_measurement_by", "operations-per-second"),
			resource.TestCheckResourceAttr(name, "throughput_measurement_value", "1000"),
			resource.TestCheckResourceAttrWith(name, "password", func(actual string) error {
				if actual != password {
					return errors.New("database password mismatch")
				}
				return nil
			}),
			resource.TestCheckResourceAttr(name, "enable_passwordless", "false"),
			resource.TestCheckResourceAttrSet(name, "public_endpoint"),
			resource.TestCheckResourceAttrSet(name, "private_endpoint"),
			resource.TestCheckResourceAttrPair(name, "enable_tls", "rediscloud_subscription_database.example", "enable_tls"),
			resource.TestCheckResourceAttr(name, "enable_default_user", "true"),
			resource.TestCheckResourceAttr(name, "query_performance_factor", "2x"),
			resource.TestCheckResourceAttr(name, "auto_minor_version_upgrade", "true"),
			resource.TestCheckResourceAttr(name, "tags.team", resourceTags.Team),
		)
	}

	alert := knownvalue.SetPartial([]knownvalue.Check{
		knownvalue.ObjectExact(map[string]knownvalue.Check{
			"name":  knownvalue.StringExact("dataset-size"),
			"value": knownvalue.Int64Exact(1),
		}),
	})
	sameValue := func(field string) statecheck.StateCheck {
		path := tfjsonpath.New(field)
		return statecheck.CompareValuePairs(dataSourceById, path, dataSourceByName, path, compare.ValuesSame())
	}

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 envchecks.ComposePreChecks(t, resourceTagsCheck, envchecks.RedisCloudCheck, cloudAccountCheck),
		ProtoV6ProviderFactories: testhelpers.ProtoV6ProviderFactories(),
		CheckDestroy:             testhelpers.CheckProSubscriptionDestroy,
		Steps: []resource.TestStep{
			{
				ConfigFile: config.StaticFile("testdata/pro_database_data_source.tf"),
				ConfigVariables: config.Variables{
					"cloud_account_name": config.StringVariable(cloudAccountName),
					"subscription_name":  config.StringVariable(subscriptionName),
					"password":           config.StringVariable(password),
					"team":               config.StringVariable(resourceTags.Team),
					"owner":              config.StringVariable(resourceTags.Owner),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					checkDataSource(dataSourceById),
					checkDataSource(dataSourceByName),
				),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(dataSourceById, tfjsonpath.New("alert"), alert),
					statecheck.ExpectKnownValue(dataSourceByName, tfjsonpath.New("alert"), alert),
					sameValue("dataset_size_in_gb"),
					sameValue("module"),
					sameValue("source_ips"),
				},
			},
		},
	})
}
