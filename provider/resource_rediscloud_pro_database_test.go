package provider_test

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"testing"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/envchecks"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/utils"
)

func TestAccResourceRedisCloudProDatabase_CRUDI(t *testing.T) {
	resourceTags, resourceTagsCheck := envchecks.BYOCResourceTagsValueAndCheck()

	name := testRandomWithPrefix()
	password := acctest.RandString(20)
	const resourceName = "rediscloud_subscription_database.example"
	const subscriptionResourceName = "rediscloud_subscription.example"
	const replicaResourceName = "rediscloud_subscription_database.example_replica"
	cloudAccountName, cloudAccountCheck := envchecks.AWSBYOCValueAndCheck()

	var subId int

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 envchecks.ComposePreChecks(t, resourceTagsCheck, envchecks.RedisCloudCheck, cloudAccountCheck),
		ProtoV6ProviderFactories: testhelpers.ProtoV6ProviderFactories(),
		CheckDestroy:             testhelpers.CheckProSubscriptionDestroy,
		Steps: []resource.TestStep{
			// Test database and replica database creation
			{
				ConfigFile: config.StaticFile("./pro/testdata/pro_database_with_replica.tf"),
				ConfigVariables: config.Variables{
					"team":              config.StringVariable(resourceTags.Team),
					"owner":             config.StringVariable(resourceTags.Owner),
					"cloud_account":     config.StringVariable(cloudAccountName),
					"subscription_name": config.StringVariable(name),
					"database_password": config.StringVariable(password),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", "example"),
					resource.TestCheckResourceAttr(resourceName, "protocol", "redis"),
					resource.TestCheckResourceAttr(resourceName, "dataset_size_in_gb", "1"),
					resource.TestCheckResourceAttr(resourceName, "replication", "false"),
					resource.TestCheckResourceAttr(resourceName, "support_oss_cluster_api", "false"),
					resource.TestCheckResourceAttr(resourceName, "resp_version", "resp3"),
					resource.TestCheckResourceAttr(resourceName, "throughput_measurement_by", "operations-per-second"),
					resource.TestCheckResourceAttr(resourceName, "throughput_measurement_value", "1000"),
					resource.TestCheckResourceAttr(resourceName, "data_persistence", "none"),
					resource.TestCheckResourceAttr(resourceName, "data_eviction", "allkeys-random"),
					resource.TestCheckResourceAttr(resourceName, "average_item_size_in_bytes", "0"),
					resource.TestCheckResourceAttr(resourceName, "client_ssl_certificate", ""),
					resource.TestCheckResourceAttr(resourceName, "periodic_backup_path", ""),
					resource.TestCheckResourceAttr(resourceName, "external_endpoint_for_oss_cluster_api", "false"),
					resource.TestCheckResourceAttr(resourceName, "password", password),
					resource.TestCheckResourceAttr(resourceName, "alert.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "alert.0.name", "dataset-size"),
					resource.TestCheckResourceAttr(resourceName, "alert.0.value", "1"),
					resource.TestCheckResourceAttr(resourceName, "modules.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "enable_default_user", "true"),
					resource.TestCheckResourceAttr(resourceName, "auto_minor_version_upgrade", "true"),
					resource.TestCheckResourceAttr(resourceName, "redis_version", "8.2"),

					resource.TestCheckResourceAttr(resourceName, "tags.market", "emea"),
					resource.TestCheckResourceAttr(resourceName, "tags.material", "cardboard"),

					// Replica tests
					resource.TestCheckResourceAttr(replicaResourceName, "name", "example-replica"),
					// should be the value specified in the replica config, rather than the primary database
					resource.TestCheckResourceAttr(replicaResourceName, "dataset_size_in_gb", "1"),
					resource.TestCheckResourceAttr(replicaResourceName, "replica_of.#", "1"),

					// Test databases exist
					func(s *terraform.State) error {
						r := s.RootModule().Resources[subscriptionResourceName]

						var err error
						subId, err = strconv.Atoi(r.Primary.ID)
						if err != nil {
							return fmt.Errorf("couldn't parse the subscription ID: %s", redis.StringValue(&r.Primary.ID))
						}

						apiClient := client.MustTestClient(t)
						sub, err := apiClient.Client.Subscription.Get(context.TODO(), subId)
						if err != nil {
							return err
						}

						if redis.StringValue(sub.Name) != name {
							return fmt.Errorf("unexpected name value: %s", redis.StringValue(sub.Name))
						}

						listDb := apiClient.Client.Database.List(context.TODO(), subId)
						if listDb.Next() != true {
							return fmt.Errorf("no database found: %w", listDb.Err())
						}
						if listDb.Err() != nil {
							return listDb.Err()
						}

						return nil
					},
				),
			},
			// Test database is updated successfully
			{
				ConfigFile: config.StaticFile("./pro/testdata/pro_database_update.tf"),
				ConfigVariables: config.Variables{
					"team":              config.StringVariable(resourceTags.Team),
					"owner":             config.StringVariable(resourceTags.Owner),
					"cloud_account":     config.StringVariable(cloudAccountName),
					"subscription_name": config.StringVariable(name),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", "example-updated"),
					resource.TestCheckResourceAttr(resourceName, "protocol", "redis"),
					resource.TestCheckResourceAttr(resourceName, "dataset_size_in_gb", "1"),
					resource.TestCheckResourceAttr(resourceName, "replication", "true"),
					resource.TestCheckResourceAttr(resourceName, "support_oss_cluster_api", "true"),
					resource.TestCheckResourceAttr(resourceName, "resp_version", "resp3"),
					resource.TestCheckResourceAttr(resourceName, "throughput_measurement_by", "operations-per-second"),
					resource.TestCheckResourceAttr(resourceName, "throughput_measurement_value", "2000"),
					resource.TestCheckResourceAttr(resourceName, "data_persistence", "aof-every-write"),
					resource.TestCheckResourceAttr(resourceName, "data_eviction", "volatile-lru"),
					resource.TestCheckResourceAttr(resourceName, "average_item_size_in_bytes", "0"),
					resource.TestCheckResourceAttr(resourceName, "client_ssl_certificate", ""),
					resource.TestCheckResourceAttr(resourceName, "periodic_backup_path", ""),
					resource.TestCheckResourceAttr(resourceName, "external_endpoint_for_oss_cluster_api", "true"),
					resource.TestCheckResourceAttr(resourceName, "password", "updated-password"),
					resource.TestCheckResourceAttr(resourceName, "alert.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "alert.0.name", "dataset-size"),
					resource.TestCheckResourceAttr(resourceName, "alert.0.value", "80"),
					resource.TestCheckResourceAttr(resourceName, "modules.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "enable_default_user", "true"),
					resource.TestCheckResourceAttr(resourceName, "redis_version", "8.2"),

					// Asserted in step 2: the step-1 subscription Read runs before any database exists, so the API hasn't populated this yet.
					resource.TestCheckResourceAttrSet(subscriptionResourceName, "prometheus_endpoint"),
				),
			},
			// Test that alerts are deleted
			{
				ConfigFile: config.StaticFile("./pro/testdata/pro_database_update_destroy_alerts.tf"),
				ConfigVariables: config.Variables{
					"team":              config.StringVariable(resourceTags.Team),
					"owner":             config.StringVariable(resourceTags.Owner),
					"cloud_account":     config.StringVariable(cloudAccountName),
					"subscription_name": config.StringVariable(name),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "alert.#", "0"),
				),
			},
			// Test that a 32-character password is generated when no password is provided
			{
				ConfigFile: config.StaticFile("./pro/testdata/pro_database_no_password.tf"),
				ConfigVariables: config.Variables{
					"team":              config.StringVariable(resourceTags.Team),
					"owner":             config.StringVariable(resourceTags.Owner),
					"cloud_account":     config.StringVariable(cloudAccountName),
					"subscription_name": config.StringVariable(name),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					func(s *terraform.State) error {
						is := s.RootModule().Resources["rediscloud_subscription_database.no_password_database"].Primary
						if len(is.Attributes["password"]) != 32 {
							return fmt.Errorf("password should be set to a random 32-character string")
						}
						return nil
					},
				),
			},
			// Test that the database is imported successfully
			{
				ConfigFile: config.StaticFile("./pro/testdata/pro_database_no_password.tf"),
				ConfigVariables: config.Variables{
					"team":              config.StringVariable(resourceTags.Team),
					"owner":             config.StringVariable(resourceTags.Owner),
					"cloud_account":     config.StringVariable(cloudAccountName),
					"subscription_name": config.StringVariable(name),
				},
				ResourceName:      "rediscloud_subscription_database.no_password_database",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ConfigFile: config.StaticFile("./pro/testdata/pro_database_delete.tf"),
				ConfigVariables: config.Variables{
					"team":              config.StringVariable(resourceTags.Team),
					"owner":             config.StringVariable(resourceTags.Owner),
					"cloud_account":     config.StringVariable(cloudAccountName),
					"subscription_name": config.StringVariable(name),
				},
				Check: resource.TestCheckResourceAttrWith(subscriptionResourceName, "id", func(id string) error {
					if id != strconv.Itoa(subId) {
						return fmt.Errorf("expected original subscription %d, got %s", subId, id)
					}
					return utils.CheckNoDatabasesForSubscription(t.Context(), subId)
				}),
			},
		},
	})
}

func TestAccResourceRedisCloudProDatabase_optionalAttributes(t *testing.T) {
	resourceTags, resourceTagsCheck := envchecks.BYOCResourceTagsValueAndCheck()

	// Test that attributes can be optional, either by setting them or not having them set when compared to CRUDI test
	name := testRandomWithPrefix()
	const resourceName = "rediscloud_subscription_database.example"
	cloudAccountName, cloudAccountCheck := envchecks.AWSBYOCValueAndCheck()
	portNumber := 10101

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 envchecks.ComposePreChecks(t, resourceTagsCheck, envchecks.RedisCloudCheck, cloudAccountCheck),
		ProtoV6ProviderFactories: testhelpers.ProtoV6ProviderFactories(),
		CheckDestroy:             testhelpers.CheckProSubscriptionDestroy,
		Steps: []resource.TestStep{
			{
				ConfigFile: config.StaticFile("./pro/testdata/pro_database_optional_attributes.tf"),
				ConfigVariables: config.Variables{
					"team":                         config.StringVariable(resourceTags.Team),
					"owner":                        config.StringVariable(resourceTags.Owner),
					"rediscloud_cloud_account":     config.StringVariable(cloudAccountName),
					"rediscloud_subscription_name": config.StringVariable(name),
					"port_number":                  config.IntegerVariable(portNumber),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "protocol", "redis"),
					resource.TestCheckResourceAttr(resourceName, "port", strconv.Itoa(portNumber)),
				),
			},
		},
	})
}

func TestAccResourceRedisCloudProDatabase_timeUtcRequiresValidInterval(t *testing.T) {
	resourceTags, resourceTagsCheck := envchecks.BYOCResourceTagsValueAndCheck()

	name := testRandomWithPrefix()
	cloudAccountName, cloudAccountCheck := envchecks.AWSBYOCValueAndCheck()

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 envchecks.ComposePreChecks(t, resourceTagsCheck, envchecks.RedisCloudCheck, cloudAccountCheck),
		ProtoV6ProviderFactories: testhelpers.ProtoV6ProviderFactories(),
		CheckDestroy:             testhelpers.CheckProSubscriptionDestroy,
		Steps: []resource.TestStep{
			{
				ConfigVariables: config.Variables{
					"team":  config.StringVariable(resourceTags.Team),
					"owner": config.StringVariable(resourceTags.Owner),
				},
				Config:      fmt.Sprintf(utils.GetTestConfig(t, "./pro/testdata/pro_database_invalid_time_utc.tf"), cloudAccountName, name),
				ExpectError: regexp.MustCompile("unexpected value at remote_backup\\.0\\.time_utc - time_utc can only be set when interval is either every-24-hours or every-12-hours"),
			},
		},
	})
}

// Tests the multi-modules feature in a database resource.
func TestAccResourceRedisCloudProDatabase_MultiModules(t *testing.T) {
	resourceTags, resourceTagsCheck := envchecks.BYOCResourceTagsValueAndCheck()

	name := testRandomWithPrefix()
	dbName := "db-multi-modules"
	const resourceName = "rediscloud_subscription_database.example"
	cloudAccountName, cloudAccountCheck := envchecks.AWSBYOCValueAndCheck()

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 envchecks.ComposePreChecks(t, resourceTagsCheck, envchecks.RedisCloudCheck, cloudAccountCheck),
		ProtoV6ProviderFactories: testhelpers.ProtoV6ProviderFactories(),
		CheckDestroy:             testhelpers.CheckProSubscriptionDestroy,
		Steps: []resource.TestStep{
			{
				ConfigVariables: config.Variables{
					"team":  config.StringVariable(resourceTags.Team),
					"owner": config.StringVariable(resourceTags.Owner),
				},
				Config: fmt.Sprintf(utils.GetTestConfig(t, "./pro/testdata/pro_database_multi_modules.tf"), cloudAccountName, name, dbName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", dbName),
					resource.TestCheckResourceAttr(resourceName, "modules.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "modules.0.name", "RedisBloom"),
					resource.TestCheckResourceAttr(resourceName, "modules.1.name", "RedisJSON"),
				),
			},
			{
				ConfigVariables: config.Variables{
					"team":  config.StringVariable(resourceTags.Team),
					"owner": config.StringVariable(resourceTags.Owner),
				},
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccResourceRedisCloudProDatabase_respversion(t *testing.T) {
	resourceTags, resourceTagsCheck := envchecks.BYOCResourceTagsValueAndCheck()

	// Test that attributes can be optional, either by setting them or not having them set when compared to CRUDI test
	name := testRandomWithPrefix()
	const resourceName = "rediscloud_subscription_database.example"
	cloudAccountName, cloudAccountCheck := envchecks.AWSBYOCValueAndCheck()
	portNumber := 10101

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 envchecks.ComposePreChecks(t, resourceTagsCheck, envchecks.RedisCloudCheck, cloudAccountCheck),
		ProtoV6ProviderFactories: testhelpers.ProtoV6ProviderFactories(),
		CheckDestroy:             testhelpers.CheckProSubscriptionDestroy,
		Steps: []resource.TestStep{
			{
				ConfigFile: config.StaticFile("./pro/testdata/pro_database_resp_versions.tf"),
				ConfigVariables: config.Variables{
					"team":                         config.StringVariable(resourceTags.Team),
					"owner":                        config.StringVariable(resourceTags.Owner),
					"rediscloud_cloud_account":     config.StringVariable(cloudAccountName),
					"rediscloud_subscription_name": config.StringVariable(name),
					"port_number":                  config.IntegerVariable(portNumber),
					"resp_version":                 config.StringVariable("resp2"),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "resp_version", "resp2"),
				),
			},
			{
				ConfigFile: config.StaticFile("./pro/testdata/pro_database_resp_versions.tf"),
				ConfigVariables: config.Variables{
					"team":                         config.StringVariable(resourceTags.Team),
					"owner":                        config.StringVariable(resourceTags.Owner),
					"rediscloud_cloud_account":     config.StringVariable(cloudAccountName),
					"rediscloud_subscription_name": config.StringVariable(name),
					"port_number":                  config.IntegerVariable(portNumber),
					"resp_version":                 config.StringVariable("resp3"),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "resp_version", "resp3"),
				),
			},
			{
				ConfigFile: config.StaticFile("./pro/testdata/pro_database_resp_versions.tf"),
				ConfigVariables: config.Variables{
					"team":                         config.StringVariable(resourceTags.Team),
					"owner":                        config.StringVariable(resourceTags.Owner),
					"rediscloud_cloud_account":     config.StringVariable(cloudAccountName),
					"rediscloud_subscription_name": config.StringVariable(name),
					"port_number":                  config.IntegerVariable(portNumber),
					"resp_version":                 config.StringVariable("best_resp_100"),
				},
				ExpectError: regexp.MustCompile("Bad Request: JSON parameter contains unsupported fields / values. JSON parse error: Cannot deserialize value of type `mappings.RespVersion` from String \"best_resp_100\": not one of the values accepted for Enum class: \\[resp2, resp3]"),
			},
		},
	})
}

func TestAccResourceRedisCloudProDatabase_autoMinorVersionUpgrade(t *testing.T) {
	resourceTags, resourceTagsCheck := envchecks.BYOCResourceTagsValueAndCheck()

	name := testRandomWithPrefix()
	databaseName := testRandomWithPrefix() + "-database"
	const resourceName = "rediscloud_subscription_database.example"
	cloudAccountName, cloudAccountCheck := envchecks.AWSBYOCValueAndCheck()

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 envchecks.ComposePreChecks(t, resourceTagsCheck, envchecks.RedisCloudCheck, cloudAccountCheck),
		ProtoV6ProviderFactories: testhelpers.ProtoV6ProviderFactories(),
		CheckDestroy:             testhelpers.CheckProSubscriptionDestroy,
		Steps: []resource.TestStep{
			// Test database creation with auto_minor_version_upgrade set to false
			{
				ConfigFile: config.StaticFile("./pro/testdata/pro_database_auto_minor_version_upgrade.tf"),
				ConfigVariables: config.Variables{
					"team":                         config.StringVariable(resourceTags.Team),
					"owner":                        config.StringVariable(resourceTags.Owner),
					"rediscloud_cloud_account":     config.StringVariable(cloudAccountName),
					"rediscloud_subscription_name": config.StringVariable(name),
					"rediscloud_database_name":     config.StringVariable(databaseName),
					"auto_minor_version_upgrade":   config.BoolVariable(false),
					"redis_version":                config.StringVariable("8.4"),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", databaseName),
					resource.TestCheckResourceAttr(resourceName, "auto_minor_version_upgrade", "false"),
					resource.TestCheckResourceAttr(resourceName, "redis_version", "8.4"),
					resource.TestCheckResourceAttr(resourceName, "redis_version_actual", "8.4"),
				),
			},
			// Test database update with auto_minor_version_upgrade set to true
			{
				ConfigFile: config.StaticFile("./pro/testdata/pro_database_auto_minor_version_upgrade.tf"),
				ConfigVariables: config.Variables{
					"team":                         config.StringVariable(resourceTags.Team),
					"owner":                        config.StringVariable(resourceTags.Owner),
					"rediscloud_cloud_account":     config.StringVariable(cloudAccountName),
					"rediscloud_subscription_name": config.StringVariable(name),
					"rediscloud_database_name":     config.StringVariable(databaseName),
					"auto_minor_version_upgrade":   config.BoolVariable(true),
					"redis_version":                config.StringVariable("8.4"),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "auto_minor_version_upgrade", "true"),
					resource.TestCheckResourceAttr(resourceName, "redis_version", "8.4"),
					resource.TestCheckResourceAttr(resourceName, "redis_version_actual", "8.4"),
				),
			},
			// Simulate that an auto_minor_version_upgrade happened: actual ("8.4") is now ahead of the
			// requested version ("8.2"). DiffSuppressFunc (utils.SuppressIfRedisVersionSatisfied) must
			// treat the request as satisfied and produce a clean plan — PlanOnly with the default
			// ExpectNonEmptyPlan=false fails if any diff sneaks through.
			{
				ConfigFile: config.StaticFile("./pro/testdata/pro_database_auto_minor_version_upgrade.tf"),
				ConfigVariables: config.Variables{
					"team":                         config.StringVariable(resourceTags.Team),
					"owner":                        config.StringVariable(resourceTags.Owner),
					"rediscloud_cloud_account":     config.StringVariable(cloudAccountName),
					"rediscloud_subscription_name": config.StringVariable(name),
					"rediscloud_database_name":     config.StringVariable(databaseName),
					"auto_minor_version_upgrade":   config.BoolVariable(true),
					"redis_version":                config.StringVariable("8.2"),
				},
				PlanOnly: true,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "auto_minor_version_upgrade", "true"),
					// DSF makes the field look unchanged, so state retains the value from the prior step.
					resource.TestCheckResourceAttr(resourceName, "redis_version", "8.4"),
					resource.TestCheckResourceAttr(resourceName, "redis_version_actual", "8.4"),
				),
			},
		},
	})
}
