package provider_test

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"testing"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/envchecks"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/utils"

	pl "github.com/RedisLabs/rediscloud-go-api/service/privatelink"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const testActiveActivePrivateLinkConfigFile = "./privatelink/testdata/active_active_private_link.tf"
const testActiveActivePrivateLinkConfigWithoutPrivateLinkFile = "./privatelink/testdata/active_active_private_link_without_privatelink.tf"

func TestAccResourceRedisCloudActiveActivePrivateLink_CRUDI(t *testing.T) {
	resourceTags, resourceTagsCheck := envchecks.BYOCResourceTagsValueAndCheck()

	const resourceName = "rediscloud_active_active_private_link.aa_private_link"
	const subscriptionResourceName = "rediscloud_active_active_subscription.aa_subscription"
	const regionsDataSourceName = "data.rediscloud_active_active_subscription_regions.aa_regions_info"
	const datasourceName = "data.rediscloud_active_active_private_link.aa_private_link"

	// Generate names reused across configs
	subName := testRandomWithPrefix() + "-aa-private-link"
	shareName := testRandomWithPrefix() + "-privatelink-aa"
	password := acctest.RandString(20)
	cloudAccountName, cloudAccountCheck := envchecks.AWSBYOCValueAndCheck()

	terraformConfig := getRedisActiveActivePrivateLinkConfigWithNames(t, subName, cloudAccountName, shareName, password)
	terraformConfigWithoutPrivateLink := getRedisActiveActivePrivateLinkConfigWithoutPrivateLink(t, subName, cloudAccountName, password)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 envchecks.ComposePreChecks(t, resourceTagsCheck, envchecks.RedisCloudCheck, cloudAccountCheck),
		ProtoV5ProviderFactories: testhelpers.ProtoV5ProviderFactories(),
		CheckDestroy:             testhelpers.CheckActiveActiveSubscriptionDestroy,
		Steps: []resource.TestStep{
			// Step 1: Create everything including privatelink
			{
				ConfigVariables: config.Variables{
					"team":  config.StringVariable(resourceTags.Team),
					"owner": config.StringVariable(resourceTags.Owner),
				},
				Config: terraformConfig,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet(resourceName, "id"),
					resource.TestCheckResourceAttrSet(resourceName, "subscription_id"),
					resource.TestCheckResourceAttrSet(resourceName, "share_name"),
					resource.TestCheckResourceAttrSet(resourceName, "region_id"),
					resource.TestCheckResourceAttr(resourceName, "principal.#", "2"),
					resource.TestCheckResourceAttrSet(resourceName, "resource_configuration_id"),
					resource.TestCheckResourceAttrSet(resourceName, "resource_configuration_arn"),
					resource.TestCheckResourceAttrSet(resourceName, "share_arn"),
					resource.TestCheckResourceAttrSet(resourceName, "connections.#"),
					resource.TestCheckResourceAttrSet(resourceName, "databases.#"),

					resource.TestCheckResourceAttrSet(datasourceName, "id"),
					resource.TestCheckResourceAttrSet(datasourceName, "subscription_id"),
					resource.TestCheckResourceAttrSet(datasourceName, "region_id"),
					resource.TestCheckResourceAttr(datasourceName, "principals.#", "2"),
					resource.TestCheckResourceAttrSet(datasourceName, "resource_configuration_id"),
					resource.TestCheckResourceAttrSet(datasourceName, "resource_configuration_arn"),
					resource.TestCheckResourceAttrSet(datasourceName, "share_arn"),
					resource.TestCheckResourceAttrSet(datasourceName, "connections.#"),
					resource.TestCheckResourceAttrSet(datasourceName, "databases.#"),
				),
			},
			// Step 2: Import test
			{
				ConfigVariables: config.Variables{
					"team":  config.StringVariable(resourceTags.Team),
					"owner": config.StringVariable(resourceTags.Owner),
				},
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			// Step 3: Remove privatelink, verify deletion via API
			{
				ConfigVariables: config.Variables{
					"team":  config.StringVariable(resourceTags.Team),
					"owner": config.StringVariable(resourceTags.Owner),
				},
				Config: terraformConfigWithoutPrivateLink,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet(subscriptionResourceName, "id"),
					testAccCheckActiveActivePrivateLinkDeleted(t.Context(), subscriptionResourceName, regionsDataSourceName),
				),
			},
		},
	})
}

func getRedisActiveActivePrivateLinkConfigWithNames(t *testing.T, subName, cloudAccountName, shareName, password string) string {
	content := utils.GetTestConfig(t, testActiveActivePrivateLinkConfigFile)
	return fmt.Sprintf(content, subName, cloudAccountName, shareName, password)
}

func getRedisActiveActivePrivateLinkConfigWithoutPrivateLink(t *testing.T, subName, cloudAccountName, password string) string {
	content := utils.GetTestConfig(t, testActiveActivePrivateLinkConfigWithoutPrivateLinkFile)
	return fmt.Sprintf(content, subName, cloudAccountName, password)
}

func testAccCheckActiveActivePrivateLinkDeleted(ctx context.Context, subscriptionResourceName, regionsDataSourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		subResource, ok := s.RootModule().Resources[subscriptionResourceName]
		if !ok {
			return fmt.Errorf("subscription not found: %s", subscriptionResourceName)
		}

		subId, err := strconv.Atoi(subResource.Primary.ID)
		if err != nil {
			return err
		}

		// Get region_id from the regions data source
		regionsResource, ok := s.RootModule().Resources[regionsDataSourceName]
		if !ok {
			return fmt.Errorf("regions data source not found: %s", regionsDataSourceName)
		}

		regionIdStr := regionsResource.Primary.Attributes["regions.0.region_id"]
		regionId, err := strconv.Atoi(regionIdStr)
		if err != nil {
			return fmt.Errorf("could not parse region_id: %w", err)
		}

		apiClient, err := client.GetTestClient()
		if err != nil {
			return err
		}

		_, err = client.ReadWith500Retries(ctx, apiClient, func() (*pl.PrivateLink, error) {
			return apiClient.Client.PrivateLink.GetActiveActivePrivateLink(ctx, subId, regionId)
		})
		if err == nil {
			return fmt.Errorf("active-active privatelink for subscription %d region %d still exists after deletion", subId, regionId)
		}

		var notFound *pl.NotFound
		var notFoundActiveActive *pl.NotFoundActiveActive
		if !errors.As(err, &notFound) && !errors.As(err, &notFoundActiveActive) {
			return fmt.Errorf("unexpected error checking active-active privatelink: %w", err)
		}

		return nil
	}
}
