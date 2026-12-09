package pro_test

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/envchecks"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/utils"
)

func TestAccResourceRedisCloudProDatabase_UpgradeFromSDK(t *testing.T) {
	// The framework factory must reattach at the same registry address that wrote the SDKv2 state.
	t.Setenv(resource.EnvTfAccProviderNamespace, "redislabs")
	const address = "rediscloud_subscription_database.example[0]"
	fixture := config.StaticFile("testdata/pro_database_sdk_upgrade.tf")
	name := utils.RandomWithPrefix()
	cloudAccount, checkAccount := envchecks.AWSBYOCValueAndCheck()
	tags, checkTags := envchecks.BYOCResourceTagsValueAndCheck()
	resourceTags := config.MapVariable(map[string]config.Variable{
		"team":  config.StringVariable(tags.Team),
		"owner": config.StringVariable(tags.Owner),
	})
	sameID := statecheck.CompareValue(compare.ValuesSame())
	resource.Test(t, resource.TestCase{
		PreCheck:     envchecks.ComposePreChecks(t, envchecks.RedisCloudCheck, checkAccount, checkTags),
		CheckDestroy: testhelpers.CheckProSubscriptionDestroy,
		Steps: []resource.TestStep{
			{
				ConfigFile: fixture,
				ConfigVariables: config.Variables{
					"subscription_name": config.StringVariable(name),
					"cloud_account":     config.StringVariable(cloudAccount),
					"resource_tags":     resourceTags,
				},
				ConfigStateChecks: []statecheck.StateCheck{
					sameID.AddStateValue(address, tfjsonpath.New("id")),
				},
			},
			{
				ProtoV5ProviderFactories: testhelpers.ProtoV5ProviderFactories(),
				ConfigFile:               fixture,
				ConfigVariables: config.Variables{
					"subscription_name": config.StringVariable(name),
					"cloud_account":     config.StringVariable(cloudAccount),
					"resource_tags":     resourceTags,
				},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{expectEmptyDatabaseMigrationPlan(address)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					sameID.AddStateValue(address, tfjsonpath.New("id")),
					statecheck.ExpectKnownValue(address, tfjsonpath.New("name"), knownvalue.StringExact("sdk-upgrade")),
					statecheck.ExpectKnownValue(address, tfjsonpath.New("dataset_size_in_gb"), knownvalue.Float64Exact(1)),
				},
			},
			{
				ProtoV5ProviderFactories: testhelpers.ProtoV5ProviderFactories(),
				ConfigFile:               fixture,
				ConfigVariables: config.Variables{
					"subscription_name": config.StringVariable(name),
					"cloud_account":     config.StringVariable(cloudAccount),
					"resource_tags":     resourceTags,
					"create_database":   config.BoolVariable(false),
				},
				Check: resource.TestCheckResourceAttrWith("rediscloud_subscription.example", "id", func(value string) error {
					subscriptionID, err := strconv.Atoi(value)
					if err != nil {
						return err
					}
					return utils.CheckNoDatabasesForSubscription(context.Background(), subscriptionID)
				}),
			},
		},
	})
}

type expectEmptyDatabaseMigrationPlan string

func (address expectEmptyDatabaseMigrationPlan) CheckPlan(ctx context.Context, req plancheck.CheckPlanRequest, resp *plancheck.CheckPlanResponse) {
	plancheck.ExpectEmptyPlan().CheckPlan(ctx, req, resp)
	if resp.Error == nil {
		return
	}

	for _, rc := range req.Plan.ResourceChanges {
		if rc.Address != string(address) || rc.Change.Actions.NoOp() {
			continue
		}
		before, _ := rc.Change.Before.(map[string]any)
		after, _ := rc.Change.After.(map[string]any)
		var changed []string
		for name, previous := range before {
			if next, found := after[name]; !found || !reflect.DeepEqual(previous, next) {
				changed = append(changed, name)
			}
		}
		slices.Sort(changed)
		resp.Error = fmt.Errorf("%w; changed attributes: %v", resp.Error, changed)
		return
	}
}
