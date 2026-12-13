package pro_test

import (
	"context"
	"fmt"
	"maps"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/stretchr/testify/require"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/envchecks"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/pro"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/utils"
)

func TestAccActionDatabaseRestore_AfterCreate(t *testing.T) {
	vars := config.Variables{"database_name": config.StringVariable(utils.RandomWithPrefix())}
	checks := []func(*testing.T) bool{envchecks.RedisCloudCheck}
	// CI provisions an isolated subscription. A designated test subscription can exercise CMK.
	if sub := os.Getenv("REDISCLOUD_RESTORE_TEST_SUBSCRIPTION_ID"); sub != "" {
		id, err := strconv.Atoi(sub)
		require.NoError(t, err)
		require.Positive(t, id)
		vars["subscription_id"] = config.IntegerVariable(id)
	} else {
		account, checkAccount := envchecks.AWSBYOCValueAndCheck()
		tags, checkTags := envchecks.BYOCResourceTagsValueAndCheck()
		checks = append(checks, checkAccount, checkTags)
		vars["subscription_name"] = config.StringVariable(utils.RandomWithPrefix())
		vars["cloud_account"] = config.StringVariable(account)
		vars["resource_tags"] = config.MapVariable(map[string]config.Variable{
			"team":  config.StringVariable(tags.Team),
			"owner": config.StringVariable(tags.Owner),
		})
	}
	step := resource.TestStep{
		ConfigFile:      config.StaticFile("testdata/database_restore_after_create.tf"),
		ConfigVariables: vars,
	}
	var firstID string
	var firstImport time.Time
	// TestCheckResourceAttrWith uses the legacy flatmap address for count.
	step.Check = resource.TestCheckResourceAttrWith("rediscloud_subscription_database.restore.0", "id", func(value string) error {
		subID, dbID, err := pro.ToDatabaseId(value)
		if err != nil {
			return err
		}
		api, err := client.NewClient()
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		report, err := api.Client.LatestImport.Get(ctx, subID, dbID)
		if err != nil {
			return err
		}
		if report == nil || report.Response == nil || report.Response.Resource == nil {
			return fmt.Errorf("missing import result for %s", value)
		}
		result := report.Response.Resource
		if redis.StringValue(result.Status) != "succeeded" || result.LastImportTime == nil {
			return fmt.Errorf("expected a completed import for %s", value)
		}
		if firstID == "" {
			firstID = value
			firstImport = *result.LastImportTime
			return nil
		}
		if firstID != value || !firstImport.Equal(*result.LastImportTime) {
			return fmt.Errorf("a subsequent apply recreated the database or repeated the import")
		}
		return nil
	})
	unchanged := step
	unchanged.ConfigPlanChecks = resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}
	renamed := step
	renamed.ConfigVariables = maps.Clone(vars)
	renamed.ConfigVariables["database_name"] = config.StringVariable(utils.RandomWithPrefix())
	steps := []resource.TestStep{step, unchanged, renamed}
	if _, existing := vars["subscription_id"]; !existing {
		cleanup := step
		cleanup.ConfigVariables = maps.Clone(renamed.ConfigVariables)
		cleanup.ConfigVariables["create_database"] = config.BoolVariable(false)
		cleanup.Check = resource.TestCheckResourceAttrWith("rediscloud_subscription.restore.0", "id", func(value string) error {
			id, err := strconv.Atoi(value)
			if err != nil {
				return err
			}
			return utils.CheckNoDatabasesForSubscription(t.Context(), id)
		})
		steps = append(steps, cleanup)
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 envchecks.ComposePreChecks(t, checks...),
		ProtoV6ProviderFactories: testhelpers.ProtoV6ProviderFactories(),
		CheckDestroy:             testhelpers.CheckProSubscriptionDestroy,
		Steps:                    steps,
	})
}
