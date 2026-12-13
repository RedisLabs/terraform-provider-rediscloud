package provider_test

import (
	"cmp"
	"os"
	"strings"
	"testing"

	"github.com/RedisLabs/rediscloud-go-api/service/databases"
	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/envchecks"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/utils"
)

func TestAccResourceRedisCloudActiveActiveDatabase_RemoteBackup(t *testing.T) {
	requireS3Backup(t)
	const address = "rediscloud_active_active_subscription_database.example"
	const stateAddress = address + ".0"
	const backupRegion = "us-east-1"
	tags, tagsCheck := envchecks.BYOCResourceTagsValueAndCheck()
	name := utils.RandomWithPrefix(12)
	password := acctest.RandString(20)
	principal := cmp.Or(os.Getenv("REDISCLOUD_BACKUP_AWS_PRINCIPAL"), defaultBackupAWSPrincipal)
	bucket := strings.ToLower(name) + "-backup"
	storagePath := "s3://" + bucket + "/backup"
	fixture := config.StaticDirectory(remoteBackupConfigDirectory)
	sameDatabase := statecheck.CompareValue(compare.ValuesSame())
	otherRegionHasNoBackup := resource.TestCheckTypeSetElemNestedAttrs(stateAddress, "override_region.*", map[string]string{
		"name":            "us-east-2",
		"remote_backup.#": "0",
	})

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     envchecks.ComposePreChecks(t, tagsCheck, envchecks.RedisCloudCheck, envchecks.AWSProviderCheck),
		CheckDestroy: testhelpers.CheckActiveActiveSubscriptionDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV5ProviderFactories: testhelpers.ProtoV5ProviderFactories(),
				ConfigDirectory:          fixture,
				ConfigVariables: config.Variables{
					"active_active":    config.BoolVariable(true),
					"name":             config.StringVariable(name),
					"team":             config.StringVariable(tags.Team),
					"owner":            config.StringVariable(tags.Owner),
					"password":         config.StringVariable(password),
					"backup_principal": config.StringVariable(principal),
				},
				ConfigStateChecks: []statecheck.StateCheck{sameDatabase.AddStateValue(address+"[0]", tfjsonpath.New("id"))},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckTypeSetElemNestedAttrs(stateAddress, "override_region.*", map[string]string{
						"name":            backupRegion,
						"remote_backup.#": "0",
					}),
					otherRegionHasNoBackup,
				),
			},
			{
				ProtoV5ProviderFactories: testhelpers.ProtoV5ProviderFactories(),
				ConfigDirectory:          fixture,
				ConfigVariables: config.Variables{
					"active_active":    config.BoolVariable(true),
					"name":             config.StringVariable(name),
					"team":             config.StringVariable(tags.Team),
					"owner":            config.StringVariable(tags.Owner),
					"password":         config.StringVariable(password),
					"backup_principal": config.StringVariable(principal),
					"interval":         config.StringVariable(databases.BackupIntervalEvery24Hours),
					"time_utc":         config.StringVariable(backupTimeUTC),
				},
				ConfigStateChecks: []statecheck.StateCheck{sameDatabase.AddStateValue(address+"[0]", tfjsonpath.New("id"))},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckTypeSetElemNestedAttrs(stateAddress, "override_region.*", map[string]string{
						"name":                         backupRegion,
						"remote_backup.#":              "1",
						"remote_backup.0.interval":     databases.BackupIntervalEvery24Hours,
						"remote_backup.0.time_utc":     backupTimeUTC,
						"remote_backup.0.storage_type": "aws-s3",
						"remote_backup.0.storage_path": storagePath,
					}),
					otherRegionHasNoBackup,
				),
			},
			{
				ProtoV5ProviderFactories: testhelpers.ProtoV5ProviderFactories(),
				ConfigDirectory:          fixture,
				ConfigVariables: config.Variables{
					"active_active":    config.BoolVariable(true),
					"name":             config.StringVariable(name),
					"team":             config.StringVariable(tags.Team),
					"owner":            config.StringVariable(tags.Owner),
					"password":         config.StringVariable(password),
					"backup_principal": config.StringVariable(principal),
					"interval":         config.StringVariable(databases.BackupIntervalEvery6Hours),
				},
				ConfigStateChecks: []statecheck.StateCheck{sameDatabase.AddStateValue(address+"[0]", tfjsonpath.New("id"))},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckTypeSetElemNestedAttrs(stateAddress, "override_region.*", map[string]string{
						"name":                         backupRegion,
						"remote_backup.#":              "1",
						"remote_backup.0.interval":     databases.BackupIntervalEvery6Hours,
						"remote_backup.0.storage_type": "aws-s3",
						"remote_backup.0.storage_path": storagePath,
					}),
					otherRegionHasNoBackup,
					runRemoteBackup(t, stateAddress, backupRegion, bucket),
				),
			},
		},
	})
}
