package pro_test

import (
	"testing"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/RedisLabs/rediscloud-go-api/service/databases"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/stretchr/testify/require"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/pro"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/utils"
)

func TestProDatabasePlanWithDeferredModuleAndTag(t *testing.T) {
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testhelpers.FrameworkProviderFactories(nil, pro.NewProDatabaseResource),
		Steps: []resource.TestStep{{
			PlanOnly:           true,
			ExpectNonEmptyPlan: true,
			Config:             utils.GetTestConfig(t, "testdata/pro_database_deferred_values.tf"),
		}},
	})
}

func TestProDatabaseBackupWithoutTime(t *testing.T) {
	fixture := config.StaticFile("testdata/pro_database_backup_without_time.tf")
	timePath := tfjsonpath.New("remote_backup").AtSliceIndex(0).AtMapKey("time_utc")
	for _, tc := range []struct {
		name           string
		interval       string
		apiTime        *string
		configuredTime config.Variable
		wantTime       knownvalue.Check
	}{
		{name: "omitted API time", interval: databases.BackupIntervalEvery6Hours, wantTime: knownvalue.Null()},
		{name: "empty API time", interval: databases.BackupIntervalEvery6Hours, apiTime: redis.String(""), wantTime: knownvalue.Null()},
		{name: "backend default", interval: databases.BackupIntervalEvery24Hours, apiTime: redis.String("02:00"), wantTime: knownvalue.Null()},
		// SDKv2 stored an omitted time as an empty string. Recreate that state before planning with the field omitted.
		{name: "legacy empty time in state", interval: databases.BackupIntervalEvery6Hours, configuredTime: config.StringVariable(""), wantTime: knownvalue.StringExact("")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newProDatabaseFixture()
			f.db.Backup = &databases.Backup{
				Enabled:     redis.Bool(true),
				Interval:    redis.String(tc.interval),
				TimeUTC:     tc.apiTime,
				Destination: redis.String("s3://bucket/path"),
			}
			initial := config.Variables{"interval": config.StringVariable(tc.interval)}
			if tc.configuredTime != nil {
				initial["time_utc"] = tc.configuredTime
			}
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testhelpers.FrameworkProviderFactories(testhelpers.NewAPIClient(t, f.api), pro.NewProDatabaseResource),
				Steps: []resource.TestStep{
					{
						ConfigFile: fixture, ConfigVariables: initial,
						ConfigStateChecks: []statecheck.StateCheck{
							statecheck.ExpectKnownValue("test_subscription_database.db", timePath, tc.wantTime),
						},
					},
					{
						ConfigFile: fixture, ConfigVariables: config.Variables{"interval": config.StringVariable(tc.interval)},
						ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
					},
				},
			})
		})
	}
}

func TestProDatabaseRemoveBackupTime(t *testing.T) {
	fixture := config.StaticFile("testdata/pro_database_backup_without_time.tf")
	interval := config.StringVariable(databases.BackupIntervalEvery24Hours)
	f := newProDatabaseFixture()
	f.db.Backup = &databases.Backup{
		Enabled:     redis.Bool(true),
		Interval:    redis.String(databases.BackupIntervalEvery24Hours),
		TimeUTC:     redis.String("02:00"),
		Destination: redis.String("s3://bucket/path"),
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testhelpers.FrameworkProviderFactories(testhelpers.NewAPIClient(t, f.api), pro.NewProDatabaseResource),
		Steps: []resource.TestStep{
			{ConfigFile: fixture, ConfigVariables: config.Variables{"interval": interval, "time_utc": config.StringVariable("02:00")}},
			{
				ConfigFile: fixture, ConfigVariables: config.Variables{"interval": interval},
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("test_subscription_database.db", plancheck.ResourceActionUpdate),
				}},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("test_subscription_database.db", tfjsonpath.New("remote_backup").AtSliceIndex(0).AtMapKey("time_utc"), knownvalue.Null()),
				},
			},
		},
	})
	update := f.snapshot().updated
	require.NotNil(t, update.RemoteBackup)
	require.Nil(t, update.RemoteBackup.TimeUTC)
}

func TestProDatabaseRemoveBackupBlock(t *testing.T) {
	const address = "test_subscription_database.db"
	f := newProDatabaseFixture()
	f.db.Backup = &databases.Backup{
		Enabled:     redis.Bool(true),
		Interval:    redis.String(databases.BackupIntervalEvery24Hours),
		Destination: redis.String("s3://bucket/path"),
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testhelpers.FrameworkProviderFactories(testhelpers.NewAPIClient(t, f.api), pro.NewProDatabaseResource),
		Steps: []resource.TestStep{
			{
				ConfigFile:      config.StaticFile("testdata/pro_database_backup_without_time.tf"),
				ConfigVariables: config.Variables{"interval": config.StringVariable(databases.BackupIntervalEvery24Hours)},
				Check:           resource.TestCheckResourceAttr(address, "remote_backup.#", "1"),
			},
			{
				ConfigFile:      config.StaticFile("testdata/pro_database_name.tf"),
				ConfigVariables: config.Variables{"name": config.StringVariable("example")},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate)},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.TestCheckResourceAttr(address, "remote_backup.#", "0"),
			},
		},
	})
	require.Equal(t, &databases.DatabaseBackupConfig{Active: redis.Bool(false)}, f.snapshot().updated.RemoteBackup)
}

func TestProDatabaseRenameOmitsUnconfiguredRAMPercentage(t *testing.T) {
	const address = "test_subscription_database.db"
	fixture := config.StaticFile("testdata/pro_database_name.tf")
	f := newProDatabaseFixture()
	f.db.RamPercentage = redis.Int(30)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testhelpers.FrameworkProviderFactories(testhelpers.NewAPIClient(t, f.api), pro.NewProDatabaseResource),
		Steps: []resource.TestStep{
			{
				ConfigFile:      fixture,
				ConfigVariables: config.Variables{"name": config.StringVariable("example")},
				Check:           resource.TestCheckResourceAttr(address, "ram_percentage", "30"),
			},
			{
				PreConfig: func() {
					f.api.WithHandlersPaused(func() {
						f.db.RamPercentage = redis.Int(55)
					})
				},
				ConfigFile:      fixture,
				ConfigVariables: config.Variables{"name": config.StringVariable("renamed")},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
						plancheck.ExpectUnknownValue(address, tfjsonpath.New("ram_percentage")),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.TestCheckResourceAttr(address, "ram_percentage", "55"),
			},
		},
	})
	require.Nil(t, f.snapshot().updated.RamPercentage)
}
