package pro_test

import (
	"context"
	"fmt"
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
	// A designated test subscription also lets this scenario exercise customer-managed encryption.
	sub := os.Getenv("REDISCLOUD_RESTORE_TEST_SUBSCRIPTION_ID")
	if sub == "" {
		t.Skip("set REDISCLOUD_RESTORE_TEST_SUBSCRIPTION_ID to a disposable Pro subscription ID")
	}
	id, err := strconv.Atoi(sub)
	require.NoError(t, err)
	require.Positive(t, id)
	step := resource.TestStep{
		ConfigFile:      config.StaticFile("testdata/database_restore_after_create.tf"),
		ConfigVariables: config.Variables{"subscription_id": config.IntegerVariable(id), "database_name": config.StringVariable(utils.RandomWithPrefix())},
	}
	var firstID string
	var firstImport time.Time
	step.Check = resource.TestCheckResourceAttrWith("rediscloud_subscription_database.restore", "id", func(value string) error {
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
	renamed.ConfigVariables = config.Variables{
		"subscription_id": config.IntegerVariable(id),
		"database_name":   config.StringVariable(utils.RandomWithPrefix()),
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 envchecks.ComposePreChecks(t, envchecks.RedisCloudCheck),
		ProtoV5ProviderFactories: testhelpers.ProtoV5ProviderFactories(),
		Steps:                    []resource.TestStep{step, unchanged, renamed},
	})
}
