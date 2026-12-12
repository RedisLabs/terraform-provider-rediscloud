package provider_test

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"testing"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/RedisLabs/rediscloud-go-api/service/databases"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	sdkterraform "github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/envchecks"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/pro"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/utils"
)

var contractFlag = flag.Bool("contract", false,
	"Add this flag '-contract' to run tests for contract associated accounts")

var marketplaceFlag = flag.Bool("marketplace", false,
	"Add this flag '-marketplace' to run tests for marketplace associated accounts")

// Checks CRUDI (CREATE,READ,UPDATE,IMPORT) operations on the subscription resource with Redis 7.
func TestAccResourceRedisCloudProSubscription_CRUDI_Redis7(t *testing.T) {
	resourceTags, resourceTagsCheck := envchecks.BYOCResourceTagsValueAndCheck()

	name := testRandomWithPrefix()
	const resourceName = "rediscloud_subscription.example"
	cloudAccountName, cloudAccountCheck := envchecks.AWSBYOCValueAndCheck()

	var subId int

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
				Config: testAccResourceRedisCloudProSubscriptionRedis7(t, cloudAccountName, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "payment_method", "credit-card"),
					resource.TestCheckResourceAttr(resourceName, "public_endpoint_access", "true"),
					resource.TestCheckResourceAttr(resourceName, "cloud_provider.0.provider", "AWS"),
					resource.TestCheckResourceAttr(resourceName, "cloud_provider.0.region.0.preferred_availability_zones.#", "1"),
					resource.TestCheckResourceAttrSet(resourceName, "cloud_provider.0.region.0.networks.0.networking_subnet_id"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.average_item_size_in_bytes", "0"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.dataset_size_in_gb", "1"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.query_performance_factor", "4x"),

					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.modules.#", "3"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.modules.0", "RedisJSON"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.modules.1", "RedisBloom"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.modules.2", "RediSearch"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.quantity", "1"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.replication", "false"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.support_oss_cluster_api", "false"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.throughput_measurement_by", "operations-per-second"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.throughput_measurement_value", "10000"),

					resource.TestCheckResourceAttr(resourceName, "pricing.#", "0"),

					func(s *terraform.State) error {
						r := s.RootModule().Resources[resourceName]

						var err error
						subId, err = strconv.Atoi(r.Primary.ID)
						if err != nil {
							return err
						}

						apiClient := client.MustTestClient(t)
						sub, err := apiClient.Client.Subscription.Get(context.TODO(), subId)
						if err != nil {
							return err
						}

						if redis.StringValue(sub.Name) != name {
							return fmt.Errorf("unexpected name value: %s", redis.StringValue(sub.Name))
						}
						return nil
					},
				),
			},
			{
				// Checks if the changes in the creation plan are ignored.
				ConfigVariables: config.Variables{
					"team":  config.StringVariable(resourceTags.Team),
					"owner": config.StringVariable(resourceTags.Owner),
				},
				Config: fmt.Sprintf(testAccResourceRedisCloudProSubscriptionNoCreationPlan, cloudAccountName, name, "ram"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "creation_plan.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.average_item_size_in_bytes", "0"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.dataset_size_in_gb", "1"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.quantity", "1"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.replication", "false"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.support_oss_cluster_api", "false"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.throughput_measurement_by", "operations-per-second"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.throughput_measurement_value", "10000"),
				),
			},
			{
				// Checks if the changes to the payment_method are ignored.
				ConfigVariables: config.Variables{
					"team":  config.StringVariable(resourceTags.Team),
					"owner": config.StringVariable(resourceTags.Owner),
				},
				Config: fmt.Sprintf(testAccResourceRedisCloudSubscriptionChangedPaymentMethod, cloudAccountName, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "payment_method", "credit-card"),
				),
			},
			{
				ConfigVariables: config.Variables{
					"team":  config.StringVariable(resourceTags.Team),
					"owner": config.StringVariable(resourceTags.Owner),
				},
				// Checks if the payment_method and creation_plan block are ignored after the IMPORT operation.
				ResourceName: resourceName,
				ImportState:  true,
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					paymentMethod, ok := states[0].Attributes["payment_method"]
					if ok && paymentMethod != "credit-card" {
						return fmt.Errorf("Unexpected payment_method block. Should be 'credit-card', instead of  %s", paymentMethod)
					}
					creationPlan, ok := states[0].Attributes["creation_plan.#"]
					if ok && creationPlan != "0" {
						return fmt.Errorf("Unexpected creation_plan block. Should be 0, instead of  %s", creationPlan)
					}
					return nil
				},
			},
			{
				// Checks if an error is raised when a ForceNew attribute is changed and the creation_plan block is not defined.
				ConfigVariables: config.Variables{
					"team":  config.StringVariable(resourceTags.Team),
					"owner": config.StringVariable(resourceTags.Owner),
				},
				Config:       fmt.Sprintf(testAccResourceRedisCloudProSubscriptionNoCreationPlan, cloudAccountName, name, "ram-and-flash"),
				ResourceName: resourceName,
				ExpectError:  regexp.MustCompile(`Error: the "creation_plan" block is required`),
			},
		},
	})
}

// Checks CRUDI (CREATE,READ,UPDATE,IMPORT) operations on the subscription resource with Redis 8.
func TestAccResourceRedisCloudProSubscription_CRUDI_Redis8(t *testing.T) {
	resourceTags, resourceTagsCheck := envchecks.BYOCResourceTagsValueAndCheck()

	name := testRandomWithPrefix()
	const resourceName = "rediscloud_subscription.example"
	cloudAccountName, cloudAccountCheck := envchecks.AWSBYOCValueAndCheck()

	var subId int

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
				Config: testAccResourceRedisCloudProSubscriptionRedis8(t, cloudAccountName, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "payment_method", "credit-card"),
					resource.TestCheckResourceAttr(resourceName, "public_endpoint_access", "true"),
					resource.TestCheckResourceAttr(resourceName, "cloud_provider.0.provider", "AWS"),
					resource.TestCheckResourceAttr(resourceName, "cloud_provider.0.region.0.preferred_availability_zones.#", "1"),
					resource.TestCheckResourceAttrSet(resourceName, "cloud_provider.0.region.0.networks.0.networking_subnet_id"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.average_item_size_in_bytes", "0"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.dataset_size_in_gb", "1"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.query_performance_factor", "4x"),

					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.modules.#", "0"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.quantity", "1"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.replication", "false"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.support_oss_cluster_api", "false"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.throughput_measurement_by", "operations-per-second"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.throughput_measurement_value", "10000"),

					resource.TestCheckResourceAttr(resourceName, "pricing.#", "0"),

					func(s *terraform.State) error {
						r := s.RootModule().Resources[resourceName]

						var err error
						subId, err = strconv.Atoi(r.Primary.ID)
						if err != nil {
							return err
						}

						apiClient := client.MustTestClient(t)
						sub, err := apiClient.Client.Subscription.Get(context.TODO(), subId)
						if err != nil {
							return err
						}

						if redis.StringValue(sub.Name) != name {
							return fmt.Errorf("unexpected name value: %s", redis.StringValue(sub.Name))
						}
						return nil
					},
				),
			},
			{
				// Checks if the changes in the creation plan are ignored.
				ConfigVariables: config.Variables{
					"team":  config.StringVariable(resourceTags.Team),
					"owner": config.StringVariable(resourceTags.Owner),
				},
				Config: fmt.Sprintf(testAccResourceRedisCloudProSubscriptionNoCreationPlan, cloudAccountName, name, "ram"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "creation_plan.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.average_item_size_in_bytes", "0"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.dataset_size_in_gb", "1"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.quantity", "1"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.replication", "false"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.support_oss_cluster_api", "false"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.throughput_measurement_by", "operations-per-second"),
					resource.TestCheckResourceAttr(resourceName, "creation_plan.0.throughput_measurement_value", "10000"),
				),
			},
			{
				// Checks if the changes to the payment_method are ignored.
				ConfigVariables: config.Variables{
					"team":  config.StringVariable(resourceTags.Team),
					"owner": config.StringVariable(resourceTags.Owner),
				},
				Config: fmt.Sprintf(testAccResourceRedisCloudSubscriptionChangedPaymentMethod, cloudAccountName, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "payment_method", "credit-card"),
				),
			},
			{
				ConfigVariables: config.Variables{
					"team":  config.StringVariable(resourceTags.Team),
					"owner": config.StringVariable(resourceTags.Owner),
				},
				// Checks if the payment_method and creation_plan block are ignored after the IMPORT operation.
				ResourceName: resourceName,
				ImportState:  true,
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					paymentMethod, ok := states[0].Attributes["payment_method"]
					if ok && paymentMethod != "credit-card" {
						return fmt.Errorf("Unexpected payment_method block. Should be 'credit-card', instead of  %s", paymentMethod)
					}
					creationPlan, ok := states[0].Attributes["creation_plan.#"]
					if ok && creationPlan != "0" {
						return fmt.Errorf("Unexpected creation_plan block. Should be 0, instead of  %s", creationPlan)
					}
					return nil
				},
			},
			{
				// Checks if an error is raised when a ForceNew attribute is changed and the creation_plan block is not defined.
				ConfigVariables: config.Variables{
					"team":  config.StringVariable(resourceTags.Team),
					"owner": config.StringVariable(resourceTags.Owner),
				},
				Config:       fmt.Sprintf(testAccResourceRedisCloudProSubscriptionNoCreationPlan, cloudAccountName, name, "ram-and-flash"),
				ResourceName: resourceName,
				ExpectError:  regexp.MustCompile(`Error: the "creation_plan" block is required`),
			},
		},
	})
}

func TestAccResourceRedisCloudProSubscription_DeploymentReplacement(t *testing.T) {
	resourceTags, resourceTagsCheck := envchecks.BYOCResourceTagsValueAndCheck()
	cloudAccountName, cloudAccountCheck := envchecks.AWSBYOCValueAndCheck()
	name := testRandomWithPrefix()
	const resourceName = "rediscloud_subscription.example"

	var previousID string
	checkNewSubscriptionID := resource.TestCheckResourceAttrWith(resourceName, "id", func(id string) error {
		if id == "" {
			return fmt.Errorf("subscription ID is empty")
		}
		if id == previousID {
			return fmt.Errorf("expected a new subscription ID after replacement, got %s", id)
		}
		previousID = id
		return nil
	})

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 envchecks.ComposePreChecks(t, resourceTagsCheck, envchecks.RedisCloudCheck, cloudAccountCheck),
		ProtoV6ProviderFactories: testhelpers.ProtoV6ProviderFactories(),
		CheckDestroy:             testhelpers.CheckProSubscriptionDestroy,
		Steps: []resource.TestStep{
			{
				ConfigFile: config.StaticFile("./pro/testdata/pro_subscription_replacement.tf"),
				ConfigVariables: config.Variables{
					"team":                        config.StringVariable(resourceTags.Team),
					"owner":                       config.StringVariable(resourceTags.Owner),
					"name":                        config.StringVariable(name),
					"cloud_account_name":          config.StringVariable(cloudAccountName),
					"region":                      config.StringVariable("eu-west-1"),
					"multiple_availability_zones": config.BoolVariable(false),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckTypeSetElemNestedAttrs(resourceName, "cloud_provider.0.region.*", map[string]string{
						"region":                      "eu-west-1",
						"multiple_availability_zones": "false",
					}),
					checkNewSubscriptionID,
				),
			},
			{
				ConfigFile: config.StaticFile("./pro/testdata/pro_subscription_replacement.tf"),
				ConfigVariables: config.Variables{
					"team":                        config.StringVariable(resourceTags.Team),
					"owner":                       config.StringVariable(resourceTags.Owner),
					"name":                        config.StringVariable(name),
					"cloud_account_name":          config.StringVariable(cloudAccountName),
					"region":                      config.StringVariable("eu-west-1"),
					"multiple_availability_zones": config.BoolVariable(true),
				},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckTypeSetElemNestedAttrs(resourceName, "cloud_provider.0.region.*", map[string]string{
						"region":                      "eu-west-1",
						"multiple_availability_zones": "true",
					}),
					checkNewSubscriptionID,
				),
			},
			{
				ConfigFile: config.StaticFile("./pro/testdata/pro_subscription_replacement.tf"),
				ConfigVariables: config.Variables{
					"team":                        config.StringVariable(resourceTags.Team),
					"owner":                       config.StringVariable(resourceTags.Owner),
					"name":                        config.StringVariable(name),
					"cloud_account_name":          config.StringVariable(cloudAccountName),
					"region":                      config.StringVariable("eu-west-2"),
					"multiple_availability_zones": config.BoolVariable(true),
				},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckTypeSetElemNestedAttrs(resourceName, "cloud_provider.0.region.*", map[string]string{
						"region":                      "eu-west-2",
						"multiple_availability_zones": "true",
					}),
					checkNewSubscriptionID,
				),
			},
		},
	})
}

func TestAccResourceRedisCloudProSubscription_preferredAZsModulesOptional(t *testing.T) {
	resourceTags, resourceTagsCheck := envchecks.BYOCResourceTagsValueAndCheck()
	tagVariables := config.Variables{
		"team":  config.StringVariable(resourceTags.Team),
		"owner": config.StringVariable(resourceTags.Owner),
	}

	name := testRandomWithPrefix()
	const resourceName = "rediscloud_subscription.example"
	cloudAccountName, cloudAccountCheck := envchecks.AWSBYOCValueAndCheck()

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 envchecks.ComposePreChecks(t, resourceTagsCheck, envchecks.RedisCloudCheck, cloudAccountCheck),
		ProtoV6ProviderFactories: testhelpers.ProtoV6ProviderFactories(),
		CheckDestroy:             testhelpers.CheckProSubscriptionDestroy,
		Steps: []resource.TestStep{
			{
				ConfigVariables: tagVariables,
				Config:          fmt.Sprintf(testAccResourceRedisCloudProSubscriptionPreferredAZsModulesOptional, cloudAccountName, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "cloud_provider.0.region.0.preferred_availability_zones.#", "1"),
				),
			},
		},
	})
}

func TestAccResourceRedisCloudProSubscription_createUpdateContractPayment(t *testing.T) {
	if !*contractFlag {
		t.Skip("The '-contract' parameter wasn't provided in the test command.")
	}

	resourceTags, resourceTagsCheck := envchecks.BYOCResourceTagsValueAndCheck()
	tagVariables := config.Variables{
		"team":  config.StringVariable(resourceTags.Team),
		"owner": config.StringVariable(resourceTags.Owner),
	}

	name := testRandomWithPrefix()
	updatedName := fmt.Sprintf("%v-updatedName", name)
	const resourceName = "rediscloud_subscription.example"
	cloudAccountName, cloudAccountCheck := envchecks.AWSBYOCValueAndCheck()

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 envchecks.ComposePreChecks(t, resourceTagsCheck, envchecks.RedisCloudCheck, cloudAccountCheck),
		ProtoV6ProviderFactories: testhelpers.ProtoV6ProviderFactories(),
		CheckDestroy:             testhelpers.CheckProSubscriptionDestroy,
		Steps: []resource.TestStep{
			{
				ConfigVariables: tagVariables,
				Config:          fmt.Sprintf(testAccResourceRedisCloudProSubscriptionContractPayment, cloudAccountName, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "cloud_provider.0.provider", "AWS"),
					resource.TestCheckResourceAttr(resourceName, "cloud_provider.0.region.0.preferred_availability_zones.#", "1"),
					resource.TestCheckResourceAttrSet(resourceName, "cloud_provider.0.region.0.networks.0.networking_subnet_id"),
					resource.TestCheckResourceAttrSet(resourceName, "payment_method_id"),
				),
			},
			{
				ConfigVariables: tagVariables,
				Config:          fmt.Sprintf(testAccResourceRedisCloudProSubscriptionContractPayment, cloudAccountName, updatedName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet(resourceName, "payment_method_id"),
					resource.TestCheckResourceAttr(resourceName, "name", updatedName),
				),
			},
		},
	})
}

func TestAccResourceRedisCloudProSubscription_createUpdateMarketplacePayment(t *testing.T) {
	if !*marketplaceFlag {
		t.Skip("The '-marketplace' parameter wasn't provided in the test command.")
	}

	resourceTags, resourceTagsCheck := envchecks.BYOCResourceTagsValueAndCheck()
	tagVariables := config.Variables{
		"team":  config.StringVariable(resourceTags.Team),
		"owner": config.StringVariable(resourceTags.Owner),
	}

	name := testRandomWithPrefix()
	updatedName := fmt.Sprintf("%v-updatedName", name)
	const resourceName = "rediscloud_subscription.example"
	cloudAccountName, cloudAccountCheck := envchecks.AWSBYOCValueAndCheck()

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 envchecks.ComposePreChecks(t, resourceTagsCheck, envchecks.RedisCloudCheck, cloudAccountCheck),
		ProtoV6ProviderFactories: testhelpers.ProtoV6ProviderFactories(),
		CheckDestroy:             testhelpers.CheckProSubscriptionDestroy,
		Steps: []resource.TestStep{
			{
				ConfigVariables: tagVariables,
				Config:          fmt.Sprintf(testAccResourceRedisCloudSubscriptionMarketplacePayment, cloudAccountName, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "cloud_provider.0.provider", "AWS"),
					resource.TestCheckResourceAttr(resourceName, "cloud_provider.0.region.0.preferred_availability_zones.#", "1"),
					resource.TestCheckResourceAttrSet(resourceName, "cloud_provider.0.region.0.networks.0.networking_subnet_id"),
				),
			},
			{
				ConfigVariables: tagVariables,
				Config:          fmt.Sprintf(testAccResourceRedisCloudSubscriptionMarketplacePayment, cloudAccountName, updatedName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", updatedName),
				),
			},
		},
	})
}

func TestAccResourceRedisCloudProSubscription_RedisVersion(t *testing.T) {
	resourceTags, resourceTagsCheck := envchecks.BYOCResourceTagsValueAndCheck()
	tagVariables := config.Variables{
		"team":  config.StringVariable(resourceTags.Team),
		"owner": config.StringVariable(resourceTags.Owner),
	}

	name := testRandomWithPrefix()
	cloudAccountName, cloudAccountCheck := envchecks.AWSBYOCValueAndCheck()

	identifier := ""

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 envchecks.ComposePreChecks(t, resourceTagsCheck, envchecks.RedisCloudCheck, cloudAccountCheck),
		ProtoV6ProviderFactories: testhelpers.ProtoV6ProviderFactories(),
		CheckDestroy:             testhelpers.CheckProSubscriptionDestroy,
		Steps: []resource.TestStep{
			{
				ConfigVariables: tagVariables,
				Config:          fmt.Sprintf(testAccResourceRedisCloudProSubscriptionWithRedisVersion, cloudAccountName, name, ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					// Take a snapshot of the ID
					func(s *terraform.State) error {
						r := s.RootModule().Resources["rediscloud_subscription.test"]
						identifier = r.Primary.ID
						return nil
					},
				),
			},
			{
				ConfigVariables: tagVariables,
				Config:          fmt.Sprintf(testAccResourceRedisCloudProSubscriptionWithRedisVersion, cloudAccountName, name, "redis_version = \"latest\""),
				Check: resource.ComposeAggregateTestCheckFunc(
					// Take a snapshot of the ID
					func(s *terraform.State) error {
						r := s.RootModule().Resources["rediscloud_subscription.test"]
						if r.Primary.ID == identifier {
							return fmt.Errorf("entity should have a different identifier, but was still %s", identifier)
						}
						return nil
					},
				),
			},
			{
				ResourceName:            "rediscloud_subscription.test",
				ConfigVariables:         tagVariables,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"creation_plan", "redis_version"},
			},
		},
	})
}

func TestAccResourceRedisCloudProSubscription_MaintenanceWindows(t *testing.T) {
	resourceTags, resourceTagsCheck := envchecks.BYOCResourceTagsValueAndCheck()
	tagVariables := config.Variables{
		"team":  config.StringVariable(resourceTags.Team),
		"owner": config.StringVariable(resourceTags.Owner),
	}

	name := testRandomWithPrefix() + "-mw"
	resourceName := "rediscloud_subscription.example"
	datasourceName := "data.rediscloud_subscription.example"
	cloudAccountName, cloudAccountCheck := envchecks.AWSBYOCValueAndCheck()

	const defaultMW = ""
	const autoMw = `maintenance_windows {
		mode = "automatic"
	}`
	const manualMw = `maintenance_windows {
		mode = "manual"
		window {
				start_hour = 22
				duration_in_hours = 8
				days = ["Monday", "Thursday"]
		}
	}`
	const errorManualMw = `maintenance_windows {
		mode = "manual"
		# Should have windows
	}`
	const errorAutoMw = `maintenance_windows {
		mode = "automatic"
		# Should not have windows
		window {
				start_hour = 22
				duration_in_hours = 8
				days = ["Monday", "Thursday"]
		}
	}`
	const multipleManualMw = `maintenance_windows {
		mode = "manual"
		window {
				start_hour = 22
				duration_in_hours = 8
				days = ["Monday", "Thursday"]
		}
		window {
				start_hour = 12
				duration_in_hours = 6
				days = ["Friday", "Saturday", "Sunday"]
		}
	}`

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 envchecks.ComposePreChecks(t, resourceTagsCheck, envchecks.RedisCloudCheck, cloudAccountCheck),
		ProtoV6ProviderFactories: testhelpers.ProtoV6ProviderFactories(),
		CheckDestroy:             testhelpers.CheckProSubscriptionDestroy,
		Steps: []resource.TestStep{
			{
				ConfigVariables: tagVariables,
				Config:          fmt.Sprintf(testAccResourceRedisCloudProSubscriptionMaintenanceWindows, cloudAccountName, name, defaultMW),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "maintenance_windows.0.mode", "automatic"),
					resource.TestCheckResourceAttr(resourceName, "maintenance_windows.0.window.#", "0"),

					resource.TestCheckResourceAttr(datasourceName, "name", name),
					resource.TestCheckResourceAttr(datasourceName, "maintenance_windows.0.mode", "automatic"),
					resource.TestCheckResourceAttr(datasourceName, "maintenance_windows.0.window.#", "0"),
				),
			},
			{
				ConfigVariables: tagVariables,
				Config:          fmt.Sprintf(testAccResourceRedisCloudProSubscriptionMaintenanceWindows, cloudAccountName, name, autoMw),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "maintenance_windows.0.mode", "automatic"),
					resource.TestCheckResourceAttr(resourceName, "maintenance_windows.0.window.#", "0"),

					resource.TestCheckResourceAttr(datasourceName, "maintenance_windows.0.mode", "automatic"),
					resource.TestCheckResourceAttr(datasourceName, "maintenance_windows.0.window.#", "0"),
				),
			},
			{
				ConfigVariables: tagVariables,
				Config:          fmt.Sprintf(testAccResourceRedisCloudProSubscriptionMaintenanceWindows, cloudAccountName, name, manualMw),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "maintenance_windows.0.mode", "manual"),
					resource.TestCheckResourceAttr(resourceName, "maintenance_windows.0.window.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "maintenance_windows.0.window.0.start_hour", "22"),
					resource.TestCheckResourceAttr(resourceName, "maintenance_windows.0.window.0.duration_in_hours", "8"),
					resource.TestCheckResourceAttr(resourceName, "maintenance_windows.0.window.0.days.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "maintenance_windows.0.window.0.days.0", "Monday"),
					resource.TestCheckResourceAttr(resourceName, "maintenance_windows.0.window.0.days.1", "Thursday"),

					resource.TestCheckResourceAttr(datasourceName, "maintenance_windows.0.mode", "manual"),
					resource.TestCheckResourceAttr(datasourceName, "maintenance_windows.0.window.#", "1"),
					resource.TestCheckResourceAttr(datasourceName, "maintenance_windows.0.window.0.start_hour", "22"),
					resource.TestCheckResourceAttr(datasourceName, "maintenance_windows.0.window.0.duration_in_hours", "8"),
					resource.TestCheckResourceAttr(datasourceName, "maintenance_windows.0.window.0.days.#", "2"),
					resource.TestCheckResourceAttr(datasourceName, "maintenance_windows.0.window.0.days.0", "Monday"),
					resource.TestCheckResourceAttr(datasourceName, "maintenance_windows.0.window.0.days.1", "Thursday"),
				),
			},
			{
				ConfigVariables: tagVariables,
				Config:          fmt.Sprintf(testAccResourceRedisCloudProSubscriptionMaintenanceWindows, cloudAccountName, name, errorManualMw),
				ExpectError:     regexp.MustCompile("Must provide at least one maintenance window with manual maintenance mode"),
			},
			{
				ConfigVariables: tagVariables,
				Config:          fmt.Sprintf(testAccResourceRedisCloudProSubscriptionMaintenanceWindows, cloudAccountName, name, errorAutoMw),
				ExpectError:     regexp.MustCompile("Automatic mode cannot be set with a manual maintenance window"),
			},
			{
				ConfigVariables: tagVariables,
				Config:          fmt.Sprintf(testAccResourceRedisCloudProSubscriptionMaintenanceWindows, cloudAccountName, name, multipleManualMw),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "maintenance_windows.0.mode", "manual"),
					resource.TestCheckResourceAttr(resourceName, "maintenance_windows.0.window.#", "2"),

					resource.TestCheckResourceAttr(resourceName, "maintenance_windows.0.window.0.start_hour", "22"),
					resource.TestCheckResourceAttr(resourceName, "maintenance_windows.0.window.0.duration_in_hours", "8"),
					resource.TestCheckResourceAttr(resourceName, "maintenance_windows.0.window.0.days.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "maintenance_windows.0.window.0.days.0", "Monday"),
					resource.TestCheckResourceAttr(resourceName, "maintenance_windows.0.window.0.days.1", "Thursday"),

					resource.TestCheckResourceAttr(resourceName, "maintenance_windows.0.window.1.start_hour", "12"),
					resource.TestCheckResourceAttr(resourceName, "maintenance_windows.0.window.1.duration_in_hours", "6"),
					resource.TestCheckResourceAttr(resourceName, "maintenance_windows.0.window.1.days.#", "3"),
					resource.TestCheckResourceAttr(resourceName, "maintenance_windows.0.window.1.days.0", "Friday"),
					resource.TestCheckResourceAttr(resourceName, "maintenance_windows.0.window.1.days.1", "Saturday"),
					resource.TestCheckResourceAttr(resourceName, "maintenance_windows.0.window.1.days.2", "Sunday"),

					resource.TestCheckResourceAttr(datasourceName, "maintenance_windows.0.mode", "manual"),
					resource.TestCheckResourceAttr(datasourceName, "maintenance_windows.0.window.#", "2"),

					resource.TestCheckResourceAttr(datasourceName, "maintenance_windows.0.window.0.start_hour", "22"),
					resource.TestCheckResourceAttr(datasourceName, "maintenance_windows.0.window.0.duration_in_hours", "8"),
					resource.TestCheckResourceAttr(datasourceName, "maintenance_windows.0.window.0.days.#", "2"),
					resource.TestCheckResourceAttr(datasourceName, "maintenance_windows.0.window.0.days.0", "Monday"),
					resource.TestCheckResourceAttr(datasourceName, "maintenance_windows.0.window.0.days.1", "Thursday"),

					resource.TestCheckResourceAttr(datasourceName, "maintenance_windows.0.window.1.start_hour", "12"),
					resource.TestCheckResourceAttr(datasourceName, "maintenance_windows.0.window.1.duration_in_hours", "6"),
					resource.TestCheckResourceAttr(datasourceName, "maintenance_windows.0.window.1.days.#", "3"),
					resource.TestCheckResourceAttr(datasourceName, "maintenance_windows.0.window.1.days.0", "Friday"),
					resource.TestCheckResourceAttr(datasourceName, "maintenance_windows.0.window.1.days.1", "Saturday"),
					resource.TestCheckResourceAttr(datasourceName, "maintenance_windows.0.window.1.days.2", "Sunday"),
				),
			},
			{
				ConfigVariables: tagVariables,
				Config:          fmt.Sprintf(testAccResourceRedisCloudProSubscriptionMaintenanceWindows, cloudAccountName, name, autoMw),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "maintenance_windows.0.mode", "automatic"),
					resource.TestCheckResourceAttr(resourceName, "maintenance_windows.0.window.#", "0"),

					resource.TestCheckResourceAttr(datasourceName, "maintenance_windows.0.mode", "automatic"),
					resource.TestCheckResourceAttr(datasourceName, "maintenance_windows.0.window.#", "0"),
				),
			},
		},
	})
}

func TestAccResourceRedisCloudProSubscription_PublicEndpointAccess(t *testing.T) {

	name := testRandomWithPrefix()
	resourceName := "rediscloud_subscription.example"

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 envchecks.ComposePreChecks(t, envchecks.RedisCloudCheck),
		ProtoV6ProviderFactories: testhelpers.ProtoV6ProviderFactories(),
		CheckDestroy:             testhelpers.CheckProSubscriptionDestroy,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(testAccResourceRedisCloudProSubscriptionPublicEndpointDisabled, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "public_endpoint_access", "false"),
				),
			},
			{
				Config: fmt.Sprintf(testAccResourceRedisCloudProSubscriptionPublicEndpointEnabled, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "public_endpoint_access", "true"),
				),
			},
		},
	})
}

func TestRedisCloudProSubscriptionMultiAZPlan(t *testing.T) {
	cases := []struct {
		name                 string
		resourceID           string
		status               string
		previousName         string
		plannedName          string
		previousMultiAZ      bool
		plannedMultiAZ       bool
		previousCreationPlan bool
		plannedCreationPlan  bool
		wantReplacement      bool
		wantChanges          map[string]*sdkterraform.ResourceAttrDiff
		wantError            string
	}{
		{
			name: "active subscription enables Multi-AZ", resourceID: "123", status: "active",
			previousName: "example", plannedName: "example",
			previousMultiAZ: false, plannedMultiAZ: true,
			previousCreationPlan: true, plannedCreationPlan: true,
			wantReplacement: true, wantError: "",
		},
		{
			name: "active subscription disables Multi-AZ", resourceID: "123", status: "active",
			previousName: "example", plannedName: "example",
			previousMultiAZ: true, plannedMultiAZ: false,
			previousCreationPlan: true, plannedCreationPlan: true,
			wantReplacement: true, wantError: "",
		},
		{
			name: "single-AZ configuration is unchanged", resourceID: "123", status: "active",
			previousName: "example", plannedName: "example",
			previousMultiAZ: false, plannedMultiAZ: false,
			previousCreationPlan: true, plannedCreationPlan: true,
			wantReplacement: false, wantChanges: map[string]*sdkterraform.ResourceAttrDiff{}, wantError: "",
		},
		{
			name: "Multi-AZ configuration is unchanged", resourceID: "123", status: "active",
			previousName: "example", plannedName: "example",
			previousMultiAZ: true, plannedMultiAZ: true,
			previousCreationPlan: true, plannedCreationPlan: true,
			wantReplacement: false, wantChanges: map[string]*sdkterraform.ResourceAttrDiff{}, wantError: "",
		},
		{
			name: "enabling Multi-AZ requires the removed creation plan", resourceID: "123", status: "active",
			previousName: "example", plannedName: "example",
			previousMultiAZ: false, plannedMultiAZ: true,
			previousCreationPlan: true, plannedCreationPlan: false,
			wantReplacement: false, wantError: `the "creation_plan" block is required when creating or replacing a subscription`,
		},
		{
			name: "imported subscription needs a creation plan to disable Multi-AZ", resourceID: "123", status: "active",
			previousName: "example", plannedName: "example",
			previousMultiAZ: true, plannedMultiAZ: false,
			previousCreationPlan: false, plannedCreationPlan: false,
			wantReplacement: false, wantError: `the "creation_plan" block is required when creating or replacing a subscription`,
		},
		{
			name: "new subscription needs a creation plan", resourceID: "", status: "",
			previousName: "example", plannedName: "example",
			previousMultiAZ: false, plannedMultiAZ: true,
			previousCreationPlan: false, plannedCreationPlan: false,
			wantReplacement: false, wantError: `the "creation_plan" block is required when creating or replacing a subscription`,
		},
		{
			name: "pending CMK subscription retains its region exception without a creation plan", resourceID: "123", status: "encryption_key_pending",
			previousName: "example", plannedName: "example",
			previousMultiAZ: true, plannedMultiAZ: false,
			previousCreationPlan: false, plannedCreationPlan: false,
			wantReplacement: false, wantError: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := pro.ResourceRedisCloudProSubscription()
			previous := proSubscriptionPlanConfig(tc.previousName, "us-east-1", tc.previousMultiAZ, tc.previousCreationPlan, 1)
			planned := proSubscriptionPlanConfig(tc.plannedName, "us-east-1", tc.plannedMultiAZ, tc.plannedCreationPlan, 1)
			data := schema.TestResourceDataRaw(t, res.Schema, previous)
			data.SetId(tc.resourceID)

			fake := testhelpers.NewFakeAPI()
			fake.Handle("GET /subscriptions/123", func(_ *http.Request) (any, error) {
				return map[string]any{"id": 123, "status": tc.status}, nil
			})
			diff, err := res.Diff(context.Background(), data.State(), sdkterraform.NewResourceConfigRaw(planned), testhelpers.NewAPIClient(t, fake))
			if tc.wantError != "" {
				require.ErrorContains(t, err, tc.wantError)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantReplacement, diff != nil && diff.RequiresNew())
			if tc.wantChanges != nil {
				changes := map[string]*sdkterraform.ResourceAttrDiff{}
				if diff != nil {
					for key, attr := range diff.Attributes {
						if !attr.NewComputed {
							changes[key] = attr
						}
					}
				}
				require.Equal(t, tc.wantChanges, changes)
			}
		})
	}
}

// Keep this rename diff separate because its API fixture must reject subscription
// lookups. Planning a name-only change does not need subscription status.
func TestRedisCloudProSubscriptionRenamePlanWithoutSubscriptionRead(t *testing.T) {
	res := pro.ResourceRedisCloudProSubscription()
	previous := proSubscriptionPlanConfig("example", "us-east-1", true, false, 1)
	planned := proSubscriptionPlanConfig("renamed", "us-east-1", true, false, 1)
	data := schema.TestResourceDataRaw(t, res.Schema, previous)
	data.SetId("123")

	// Intentionally register no handlers so any API call during rename planning
	// returns an error and fails the test.
	api := testhelpers.NewAPIClient(t, testhelpers.NewFakeAPI())
	diff, err := res.Diff(context.Background(), data.State(), sdkterraform.NewResourceConfigRaw(planned), api)
	require.NoError(t, err)
	require.NotNil(t, diff)
	require.False(t, diff.RequiresNew())

	changes := map[string]*sdkterraform.ResourceAttrDiff{}
	for key, attr := range diff.Attributes {
		if !attr.NewComputed {
			changes[key] = attr
		}
	}
	require.Equal(t, map[string]*sdkterraform.ResourceAttrDiff{
		"name": {Old: "example", New: "renamed"},
	}, changes)
}

func TestRedisCloudProSubscriptionReplacementPlan(t *testing.T) {
	cases := []struct {
		name                string
		previousRegion      string
		plannedRegion       string
		previousMultiAZ     bool
		plannedMultiAZ      bool
		previousDatasetSize float64
		plannedDatasetSize  float64
		wantDatasetSize     string
	}{
		{
			name:           "Multi-AZ replacement uses the updated creation plan",
			previousRegion: "us-east-1", plannedRegion: "us-east-1",
			previousMultiAZ: false, plannedMultiAZ: true,
			previousDatasetSize: 1, plannedDatasetSize: 2, wantDatasetSize: "2",
		},
		{
			name:           "changing the deployment region requires replacement",
			previousRegion: "us-east-1", plannedRegion: "us-west-2",
			previousMultiAZ: false, plannedMultiAZ: false,
			previousDatasetSize: 1, plannedDatasetSize: 1, wantDatasetSize: "1",
		},
		{
			name:           "changing both the deployment region and Multi-AZ requires replacement",
			previousRegion: "us-east-1", plannedRegion: "us-west-2",
			previousMultiAZ: false, plannedMultiAZ: true,
			previousDatasetSize: 1, plannedDatasetSize: 1, wantDatasetSize: "1",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := pro.ResourceRedisCloudProSubscription()
			previous := proSubscriptionPlanConfig("example", tc.previousRegion, tc.previousMultiAZ, true, tc.previousDatasetSize)
			planned := proSubscriptionPlanConfig("example", tc.plannedRegion, tc.plannedMultiAZ, true, tc.plannedDatasetSize)
			data := schema.TestResourceDataRaw(t, res.Schema, previous)
			data.SetId("123")

			fake := testhelpers.NewFakeAPI()
			fake.Handle("GET /subscriptions/123", func(_ *http.Request) (any, error) {
				return map[string]any{"id": 123, "status": "active"}, nil
			})
			diff, err := res.Diff(context.Background(), data.State(), sdkterraform.NewResourceConfigRaw(planned), testhelpers.NewAPIClient(t, fake))
			require.NoError(t, err)
			require.NotNil(t, diff)
			require.True(t, diff.RequiresNew(), "subscription must be replaced: %#v", diff.Attributes)
			require.Contains(t, diff.Attributes, "creation_plan.0.dataset_size_in_gb")
			require.Equal(t, tc.wantDatasetSize, diff.Attributes["creation_plan.0.dataset_size_in_gb"].New)
		})
	}
}

func TestRedisCloudProSubscriptionMultiAZCMKActivation(t *testing.T) {
	res := pro.ResourceRedisCloudProSubscription()
	previous := proSubscriptionPlanConfig("example", "us-east-1", true, true, 1)
	previous["customer_managed_key_enabled"] = true
	data := schema.TestResourceDataRaw(t, res.Schema, previous)
	data.SetId("123")

	fake := testhelpers.NewFakeAPI()
	fake.Handle("GET /subscriptions/123", func(_ *http.Request) (any, error) {
		return map[string]any{
			"id":                              123,
			"name":                            "example",
			"status":                          "encryption_key_pending",
			"memoryStorage":                   "ram",
			"paymentMethodType":               "credit-card",
			"persistentStorageEncryptionType": "customer-managed-key",
			"cloudDetails": []any{map[string]any{
				"provider":       "AWS",
				"cloudAccountId": 1,
				"regions": []any{map[string]any{
					"region":                     "us-east-1",
					"multipleAvailabilityZones":  nil,
					"preferredAvailabilityZones": []string{},
				}},
			}},
		}, nil
	})
	api := testhelpers.NewAPIClient(t, fake)
	diags := res.ReadContext(context.Background(), data, api)
	require.False(t, diags.HasError(), "read diagnostics: %+v", diags)
	region := data.Get("cloud_provider.0.region").(*schema.Set).List()[0].(map[string]interface{})
	require.Equal(t, false, region["multiple_availability_zones"])

	planned := proSubscriptionPlanConfig("example", "us-east-1", true, true, 1)
	planned["customer_managed_key_enabled"] = true
	planned["customer_managed_key"] = []interface{}{map[string]interface{}{
		"resource_name": "arn:aws:kms:us-east-1:123456789012:key/example",
	}}
	diff, err := res.Diff(context.Background(), data.State(), sdkterraform.NewResourceConfigRaw(planned), api)
	require.NoError(t, err)
	require.NotNil(t, diff)
	require.False(t, diff.RequiresNew(), "CMK activation must retain the subscription: %#v", diff.Attributes)
	require.Contains(t, diff.Attributes, "customer_managed_key.#")
}

func proSubscriptionPlanConfig(name, region string, multipleAvailabilityZones, creationPlan bool, datasetSize float64) map[string]interface{} {
	configuration := map[string]interface{}{
		"name": name,
		"cloud_provider": []interface{}{map[string]interface{}{
			"provider": "AWS",
			"region": []interface{}{map[string]interface{}{
				"region":                       region,
				"multiple_availability_zones":  multipleAvailabilityZones,
				"networking_deployment_cidr":   "10.0.0.0/24",
				"preferred_availability_zones": []interface{}{},
			}},
		}},
	}
	if creationPlan {
		configuration["creation_plan"] = []interface{}{map[string]interface{}{
			"dataset_size_in_gb":           datasetSize,
			"quantity":                     1,
			"replication":                  true,
			"throughput_measurement_by":    "operations-per-second",
			"throughput_measurement_value": 1000,
		}}
	}
	return configuration
}

// Checks that modules are allocated correctly into each creation-plan db if there are multiple modules, including "RedisGraph" and the number of databases is one.
func TestUnitFlexSubModulesAllocationWhenGraphAndQuantityIsOne(t *testing.T) {

	numDatabases := 1
	planMap := map[string]interface{}{
		"average_item_size_in_bytes":   1000,
		"dataset_size_in_gb":           float64(1),
		"modules":                      []interface{}{"RedisJSON", "RedisGraph", "RedisBloom"},
		"quantity":                     numDatabases,
		"replication":                  false,
		"support_oss_cluster_api":      false,
		"throughput_measurement_by":    "operations-per-second",
		"throughput_measurement_value": 10000,
	}
	createDbs, diags := pro.BuildSubscriptionCreatePlanDatabases(databases.MemoryStorageRamAndFlash, planMap)
	assert.Empty(t, diags)
	otherDatabases := 0
	graphDatabases := 0
	for _, createDb := range createDbs {
		var modules []string
		for _, module := range createDb.Modules {
			modules = append(modules, *module.Name)
		}
		if len(modules) == 1 && modules[0] == "RedisGraph" {
			graphDatabases++
		}
		if len(modules) == 2 {
			assert.ElementsMatch(t, modules, []string{"RedisJSON", "RedisBloom"})
			otherDatabases++
		}
	}
	assert.Len(t, createDbs, 2)
	assert.True(t, graphDatabases == 1)
	assert.True(t, otherDatabases == 1)
}

// Checks that modules are allocated correctly into each creation-plan db if there are multiple modules, including "RedisGraph" and the number of databases is greater than one.
func TestUnitFlexSubModulesAllocationWhenGraphAndQuantityMoreThanOne(t *testing.T) {

	numDatabases := 5
	planMap := map[string]interface{}{
		"average_item_size_in_bytes":   0,
		"dataset_size_in_gb":           float64(1),
		"modules":                      []interface{}{"RedisJSON", "RedisGraph", "RedisBloom"},
		"quantity":                     numDatabases,
		"replication":                  false,
		"support_oss_cluster_api":      false,
		"throughput_measurement_by":    "operations-per-second",
		"throughput_measurement_value": 10000,
	}
	createDbs, diags := pro.BuildSubscriptionCreatePlanDatabases(databases.MemoryStorageRam, planMap)
	assert.Empty(t, diags)
	graphDatabases := 0
	otherDatabases := 0
	for _, createDb := range createDbs {
		var modules []string
		for _, module := range createDb.Modules {
			modules = append(modules, *module.Name)
		}
		if len(modules) == 1 && modules[0] == "RedisGraph" {
			graphDatabases++
		}
		if len(modules) == 2 {
			assert.ElementsMatch(t, modules, []interface{}{"RedisJSON", "RedisBloom"})
			otherDatabases++
		}
	}
	assert.True(t, graphDatabases == 1)
	assert.True(t, otherDatabases == numDatabases-1)
}

// Checks that modules are allocated correctly into each creation-plan db if the only module is "RedisGraph".
func TestUnitFlexSubModulesAllocationWhenOnlyGraphModule(t *testing.T) {

	numDatabases := 5
	planMap := map[string]interface{}{
		"average_item_size_in_bytes":   0,
		"dataset_size_in_gb":           float64(1),
		"modules":                      []interface{}{"RedisGraph"},
		"quantity":                     numDatabases,
		"replication":                  false,
		"support_oss_cluster_api":      false,
		"throughput_measurement_by":    "operations-per-second",
		"throughput_measurement_value": 10000,
	}
	createDbs, diags := pro.BuildSubscriptionCreatePlanDatabases(databases.MemoryStorageRam, planMap)
	assert.Len(t, createDbs, numDatabases)
	assert.Empty(t, diags)
	for _, createDb := range createDbs {
		modules := createDb.Modules
		assert.True(t, len(modules) == 1 && *modules[0].Name == "RedisGraph")
	}
}

// Checks that modules are allocated correctly into the creation-plan dbs if "RedisGraph" is not included
func TestUnitFlexSubModulesAllocationWhenNoGraph(t *testing.T) {

	numDatabases := 5
	planMap := map[string]interface{}{
		"average_item_size_in_bytes":   0,
		"dataset_size_in_gb":           float64(1),
		"modules":                      []interface{}{"RedisJSON", "RediSearch", "RedisBloom"},
		"quantity":                     numDatabases,
		"replication":                  false,
		"support_oss_cluster_api":      false,
		"throughput_measurement_by":    "number-of-shards",
		"throughput_measurement_value": 2,
	}
	createDbs, diags := pro.BuildSubscriptionCreatePlanDatabases(databases.MemoryStorageRam, planMap)
	assert.Len(t, createDbs, numDatabases)
	assert.Empty(t, diags)
	for _, createDb := range createDbs {
		var modules []string
		for _, module := range createDb.Modules {
			modules = append(modules, *module.Name)
		}
		assert.Len(t, modules, 3)
		assert.ElementsMatch(t, modules, []interface{}{"RedisJSON", "RedisBloom", "RediSearch"})
	}
}

func TestUnitFlexSubNoModulesInCreatePlanDatabases(t *testing.T) {

	planMap := map[string]interface{}{
		"average_item_size_in_bytes":   0,
		"dataset_size_in_gb":           float64(1),
		"modules":                      []interface{}{},
		"quantity":                     2,
		"replication":                  false,
		"support_oss_cluster_api":      false,
		"throughput_measurement_by":    "operations-per-second",
		"throughput_measurement_value": 10000,
	}
	createDbs, diags := pro.BuildSubscriptionCreatePlanDatabases(databases.MemoryStorageRam, planMap)
	assert.Len(t, createDbs, 2)
	assert.Empty(t, diags)
	for _, createDb := range createDbs {
		modules := createDb.Modules
		assert.Len(t, modules, 0)
	}
}

func TestUnitFlexSubNoAverageItemSizeInBytes(t *testing.T) {

	planMap := map[string]interface{}{
		"average_item_size_in_bytes":   0, // 0 is the value that is returned when the field is not present
		"dataset_size_in_gb":           float64(1),
		"modules":                      []interface{}{},
		"quantity":                     2,
		"replication":                  false,
		"support_oss_cluster_api":      false,
		"throughput_measurement_by":    "operations-per-second",
		"throughput_measurement_value": 10000,
	}
	createDbs, diags := pro.BuildSubscriptionCreatePlanDatabases(databases.MemoryStorageRam, planMap)
	assert.Len(t, createDbs, 2)
	assert.Empty(t, diags)
	for _, createDb := range createDbs {
		assert.Nil(t, createDb.AverageItemSizeInBytes)
	}
}

func TestUnitFlexSubRediSearchThroughputMeasurementWhenReplicationIsFalse(t *testing.T) {

	planMap := map[string]interface{}{
		"average_item_size_in_bytes":   0,
		"dataset_size_in_gb":           float64(1),
		"modules":                      []interface{}{"RediSearch"},
		"quantity":                     2,
		"replication":                  false,
		"support_oss_cluster_api":      false,
		"throughput_measurement_by":    "number-of-shards",
		"throughput_measurement_value": 2,
	}
	createDbs, diags := pro.BuildSubscriptionCreatePlanDatabases(databases.MemoryStorageRam, planMap)
	assert.Empty(t, diags)
	createDb := createDbs[0]
	assert.Equal(t, "number-of-shards", *createDb.ThroughputMeasurement.By)
	assert.Equal(t, 2, *createDb.ThroughputMeasurement.Value)
}

func TestUnitFlexSubRediSearchThroughputMeasurementWhenReplicationIsTrue(t *testing.T) {

	planMap := map[string]interface{}{
		"average_item_size_in_bytes":   0,
		"dataset_size_in_gb":           float64(1),
		"modules":                      []interface{}{"RediSearch"},
		"quantity":                     2,
		"replication":                  true,
		"support_oss_cluster_api":      false,
		"throughput_measurement_by":    "number-of-shards",
		"throughput_measurement_value": 2,
	}
	createDbs, diags := pro.BuildSubscriptionCreatePlanDatabases(databases.MemoryStorageRam, planMap)
	assert.Empty(t, diags)
	createDb := createDbs[0]
	assert.Equal(t, "number-of-shards", *createDb.ThroughputMeasurement.By)
	assert.Equal(t, 2, *createDb.ThroughputMeasurement.Value)
}

func TestUnitFlexSubRedisGraphThroughputMeasurementWhenReplicationIsFalse(t *testing.T) {

	planMap := map[string]interface{}{
		"average_item_size_in_bytes":   0,
		"dataset_size_in_gb":           float64(1),
		"modules":                      []interface{}{"RedisGraph"},
		"quantity":                     2,
		"replication":                  false,
		"support_oss_cluster_api":      false,
		"throughput_measurement_by":    "number-of-shards",
		"throughput_measurement_value": 2,
	}
	createDbs, diags := pro.BuildSubscriptionCreatePlanDatabases(databases.MemoryStorageRam, planMap)
	assert.Empty(t, diags)
	createDb := createDbs[0]
	assert.Equal(t, "operations-per-second", *createDb.ThroughputMeasurement.By)
	assert.Equal(t, 2*250, *createDb.ThroughputMeasurement.Value)
}

func TestUnitFlexSubRedisGraphThroughputMeasurementWhenReplicationIsTrue(t *testing.T) {

	planMap := map[string]interface{}{
		"average_item_size_in_bytes":   1000,
		"dataset_size_in_gb":           float64(1),
		"modules":                      []interface{}{"RedisGraph"},
		"quantity":                     2,
		"replication":                  true,
		"support_oss_cluster_api":      false,
		"throughput_measurement_by":    "number-of-shards",
		"throughput_measurement_value": 2,
	}
	createDbs, diags := pro.BuildSubscriptionCreatePlanDatabases(databases.MemoryStorageRam, planMap)
	assert.Len(t, diags, 1, "Warning should be reported when storage was ram and using `average_item_size_in_bytes`")
	assert.False(t, diags.HasError(), "diagnostic should be a warning, not an error")
	createDb := createDbs[0]
	assert.Equal(t, "operations-per-second", *createDb.ThroughputMeasurement.By)
	assert.Equal(t, 2*500, *createDb.ThroughputMeasurement.Value)
}

const testAccResourceRedisCloudProSubscriptionWithRedisVersion = `
variable "team" {
  type = string
}

variable "owner" {
  type = string
}

data "rediscloud_payment_method" "card" {
	card_type = "Visa"
	last_four_numbers = "5556"
}

data "rediscloud_cloud_account" "account" {
  exclude_internal_account = true
  provider_type = "AWS" 
  name = "%s"
}

resource "rediscloud_subscription" "test" {

  name = "%s"
  payment_method_id = data.rediscloud_payment_method.card.id
  memory_storage = "ram"
  # redis_version here
  %s

  allowlist {
    cidrs = ["192.168.0.0/16"]
    security_group_ids = []
  }

  cloud_provider {
    resource_tags = {
      team  = var.team
      owner = var.owner
    }

    provider = data.rediscloud_cloud_account.account.provider_type
    cloud_account_id = data.rediscloud_cloud_account.account.id
    region {
      region = "eu-west-1"
      networking_deployment_cidr = "10.0.0.0/24"
      preferred_availability_zones = ["eu-west-1a"]
    }
  }

  creation_plan {
    dataset_size_in_gb = 1
    quantity = 1
    replication=false
    support_oss_cluster_api=false
    throughput_measurement_by = "operations-per-second"
    throughput_measurement_value = 10000
    modules = []
  }
}
`

const testAccResourceRedisCloudProSubscriptionPreferredAZsModulesOptional = `
variable "team" {
  type = string
}

variable "owner" {
  type = string
}

data "rediscloud_payment_method" "card" {
	card_type = "Visa"
	last_four_numbers = "5556"
}

data "rediscloud_cloud_account" "account" {
  exclude_internal_account = true
  provider_type = "AWS" 
  name = "%s"
}

resource "rediscloud_subscription" "example" {

  name = "%s"
  payment_method_id = data.rediscloud_payment_method.card.id
  memory_storage = "ram"

  allowlist {
    cidrs = ["192.168.0.0/16"]
    security_group_ids = []
  }

  cloud_provider {
    resource_tags = {
      team  = var.team
      owner = var.owner
    }

    provider = data.rediscloud_cloud_account.account.provider_type
    cloud_account_id = data.rediscloud_cloud_account.account.id
    region {
      region = "eu-west-1"
      networking_deployment_cidr = "10.0.0.0/24"
    }
  }

  creation_plan {
    dataset_size_in_gb = 1
    quantity = 1
    replication=false
    support_oss_cluster_api=false
    throughput_measurement_by = "operations-per-second"
    throughput_measurement_value = 10000
  }
}
`

// TF config for provisioning a subscription without the creation_plan block.
const testAccResourceRedisCloudProSubscriptionNoCreationPlan = `variable "team" {
  type = string
}

variable "owner" {
  type = string
}

data "rediscloud_payment_method" "card" {
	card_type = "Visa"
	last_four_numbers = "5556"
}

data "rediscloud_cloud_account" "account" {
  exclude_internal_account = true
  provider_type = "AWS"
  name = "%s"
}

resource "rediscloud_subscription" "example" {

  name = "%s"
  payment_method_id = data.rediscloud_payment_method.card.id
  memory_storage = "%s"

  allowlist {
    cidrs = ["192.168.0.0/16"]
    security_group_ids = []
  }

  cloud_provider {
    resource_tags = {
      team  = var.team
      owner = var.owner
    }
    provider = data.rediscloud_cloud_account.account.provider_type
    cloud_account_id = data.rediscloud_cloud_account.account.id
    region {
      region = "eu-west-1"
      networking_deployment_cidr = "10.0.0.0/24"
      preferred_availability_zones = ["eu-west-1a"]
    }
  }
}
`

const testAccResourceRedisCloudSubscriptionChangedPaymentMethod = `variable "team" {
  type = string
}

variable "owner" {
  type = string
}

data "rediscloud_cloud_account" "account" {
  exclude_internal_account = true
  provider_type = "AWS" 
  name = "%s"
}

resource "rediscloud_subscription" "example" {

  name = "%s"
  payment_method = "marketplace"
  memory_storage = "ram"

  allowlist {
    cidrs = ["192.168.0.0/16"]
    security_group_ids = []
  }

  cloud_provider {
    resource_tags = {
      team  = var.team
      owner = var.owner
    }
    provider = data.rediscloud_cloud_account.account.provider_type
    cloud_account_id = data.rediscloud_cloud_account.account.id
    region {
      region = "eu-west-1"
      networking_deployment_cidr = "10.0.0.0/24"
      preferred_availability_zones = ["eu-west-1a"]
    }
  }

  creation_plan {
    dataset_size_in_gb = 1
    quantity = 1
    replication=false
    support_oss_cluster_api=false
    throughput_measurement_by = "operations-per-second"
    throughput_measurement_value = 10000
    modules = ["RedisJSON", "RedisBloom"]
  }
}
`

const testAccResourceRedisCloudProSubscriptionContractPayment = `
variable "team" {
  type = string
}

variable "owner" {
  type = string
}


data "rediscloud_cloud_account" "account" {
  exclude_internal_account = true
  provider_type = "AWS" 
  name = "%s"
}

resource "rediscloud_subscription" "example" {

  name = "%s"
  memory_storage = "ram"

  allowlist {
    cidrs = ["192.168.0.0/16"]
    security_group_ids = []
  }

  cloud_provider {
    resource_tags = {
      team  = var.team
      owner = var.owner
    }

    provider = data.rediscloud_cloud_account.account.provider_type
    cloud_account_id = data.rediscloud_cloud_account.account.id
    region {
      region = "eu-west-1"
      networking_deployment_cidr = "10.0.0.0/24"
      preferred_availability_zones = ["eu-west-1a"]
    }
  }

  creation_plan {
    dataset_size_in_gb = 2
    quantity = 1
    replication=false
    support_oss_cluster_api=false
    throughput_measurement_by = "operations-per-second"
    throughput_measurement_value = 10000
    modules = []
  }
}
`

const testAccResourceRedisCloudSubscriptionMarketplacePayment = `
variable "team" {
  type = string
}

variable "owner" {
  type = string
}


data "rediscloud_cloud_account" "account" {
  exclude_internal_account = true
  provider_type = "AWS" 
  name = "%s"
}

resource "rediscloud_subscription" "example" {

  name = "%s"
  memory_storage = "ram"
  payment_method = "marketplace"

  allowlist {
    cidrs = ["192.168.0.0/16"]
    security_group_ids = []
  }

  cloud_provider {
    resource_tags = {
      team  = var.team
      owner = var.owner
    }

    provider = data.rediscloud_cloud_account.account.provider_type
    cloud_account_id = data.rediscloud_cloud_account.account.id
    region {
      region = "eu-west-1"
      networking_deployment_cidr = "10.0.0.0/24"
      preferred_availability_zones = ["eu-west-1a"]
    }
  }

  creation_plan {
    dataset_size_in_gb = 2
    quantity = 1
    replication=false
    support_oss_cluster_api=false
    throughput_measurement_by = "operations-per-second"
    throughput_measurement_value = 10000
    modules = []
  }
}
`

const testAccResourceRedisCloudProSubscriptionMaintenanceWindows = `
variable "team" {
  type = string
}

variable "owner" {
  type = string
}

data "rediscloud_payment_method" "card" {
	card_type = "Visa"
	last_four_numbers = "5556"
}

data "rediscloud_cloud_account" "account" {
  exclude_internal_account = true
  provider_type = "AWS" 
  name = "%s"
}

resource "rediscloud_subscription" "example" {

  name = "%s"
  payment_method = "credit-card"
  payment_method_id = data.rediscloud_payment_method.card.id
  memory_storage = "ram"

  cloud_provider {
    resource_tags = {
      team  = var.team
      owner = var.owner
    }

    provider = data.rediscloud_cloud_account.account.provider_type
    cloud_account_id = data.rediscloud_cloud_account.account.id
    region {
      region = "eu-west-1"
      networking_deployment_cidr = "10.0.24.0/24"
      preferred_availability_zones = ["eu-west-1a"]
    }
  }

  creation_plan {
    dataset_size_in_gb = 1
    quantity = 1
    replication=false
    support_oss_cluster_api=false
    throughput_measurement_by = "operations-per-second"
    throughput_measurement_value = 10000
  }

  %s
}

data "rediscloud_subscription" "example" {
	name = rediscloud_subscription.example.name
}
`

const testAccResourceRedisCloudProSubscriptionPublicEndpointDisabled = `
data "rediscloud_payment_method" "card" {
  card_type         = "Visa"
  last_four_numbers = "5556"
}

resource "rediscloud_subscription" "example" {
  name                   = "%s"
  payment_method         = "credit-card"
  payment_method_id      = data.rediscloud_payment_method.card.id
  memory_storage         = "ram"
  public_endpoint_access = false

  cloud_provider {
    region {
      region                     = "eu-west-1"
      networking_deployment_cidr = "10.0.0.0/24"
    }
  }

  creation_plan {
    dataset_size_in_gb           = 1
    quantity                     = 1
    replication                  = false
    support_oss_cluster_api      = false
    throughput_measurement_by    = "operations-per-second"
    throughput_measurement_value = 10000
  }
}
`

const testAccResourceRedisCloudProSubscriptionPublicEndpointEnabled = `
data "rediscloud_payment_method" "card" {
  card_type         = "Visa"
  last_four_numbers = "5556"
}

resource "rediscloud_subscription" "example" {
  name                   = "%s"
  payment_method         = "credit-card"
  payment_method_id      = data.rediscloud_payment_method.card.id
  memory_storage         = "ram"
  public_endpoint_access = true

  cloud_provider {
    region {
      region                     = "eu-west-1"
      networking_deployment_cidr = "10.0.0.0/24"
    }
  }

  creation_plan {
    dataset_size_in_gb           = 1
    quantity                     = 1
    replication                  = false
    support_oss_cluster_api      = false
    throughput_measurement_by    = "operations-per-second"
    throughput_measurement_value = 10000
  }
}
`

func testAccResourceRedisCloudProSubscriptionRedis7(t *testing.T, cloudAccountName string, subscriptionName string) string {
	content := utils.GetTestConfig(t, "./pro/testdata/pro_subscription_redis7.tf")
	return fmt.Sprintf(content, cloudAccountName, subscriptionName)
}

func testAccResourceRedisCloudProSubscriptionRedis8(t *testing.T, cloudAccountName string, subscriptionName string) string {
	content := utils.GetTestConfig(t, "./pro/testdata/pro_subscription_redis8.tf")
	return fmt.Sprintf(content, cloudAccountName, subscriptionName)
}
