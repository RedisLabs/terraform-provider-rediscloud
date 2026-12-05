package provider_test

import (
	"cmp"
	"os"
	"strings"
	"testing"

	"github.com/RedisLabs/rediscloud-go-api/service/databases"
	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/envchecks"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/utils"
)

func TestAccResourceRedisCloudProDatabase_RemoteBackup(t *testing.T) {
	requireS3Backup(t)
	const address = "rediscloud_subscription_database.example"
	const stateAddress = address + ".0"
	tags, tagsCheck := envchecks.BYOCResourceTagsValueAndCheck()
	name := utils.RandomWithPrefix(12)
	principal := cmp.Or(os.Getenv("REDISCLOUD_BACKUP_AWS_PRINCIPAL"), defaultBackupAWSPrincipal)
	bucket := strings.ToLower(name) + "-backup"
	storagePath := "s3://" + bucket + "/backup"
	fixture := config.StaticDirectory(remoteBackupConfigDirectory)
	sameDatabase := statecheck.CompareValue(compare.ValuesSame())

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:     envchecks.ComposePreChecks(t, tagsCheck, envchecks.RedisCloudCheck, envchecks.AWSProviderCheck),
		CheckDestroy: testhelpers.CheckProSubscriptionDestroy,
		Steps: []resource.TestStep{
			{
				ProtoV5ProviderFactories: testhelpers.ProtoV5ProviderFactories(),
				ConfigDirectory:          fixture,
				ConfigVariables: config.Variables{
					"name":             config.StringVariable(name),
					"team":             config.StringVariable(tags.Team),
					"owner":            config.StringVariable(tags.Owner),
					"backup_principal": config.StringVariable(principal),
					"interval":         config.StringVariable(databases.BackupIntervalEvery24Hours),
					"time_utc":         config.StringVariable(backupTimeUTC),
				},
				ConfigStateChecks: []statecheck.StateCheck{sameDatabase.AddStateValue(address+"[0]", tfjsonpath.New("id"))},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(stateAddress, "remote_backup.#", "1"),
					resource.TestCheckResourceAttr(stateAddress, "remote_backup.0.interval", databases.BackupIntervalEvery24Hours),
					resource.TestCheckResourceAttr(stateAddress, "remote_backup.0.time_utc", backupTimeUTC),
					resource.TestCheckResourceAttr(stateAddress, "remote_backup.0.storage_type", "aws-s3"),
					resource.TestCheckResourceAttr(stateAddress, "remote_backup.0.storage_path", storagePath),
				),
			},
			{
				ProtoV5ProviderFactories: testhelpers.ProtoV5ProviderFactories(),
				ConfigDirectory:          fixture,
				ConfigVariables: config.Variables{
					"name":             config.StringVariable(name),
					"team":             config.StringVariable(tags.Team),
					"owner":            config.StringVariable(tags.Owner),
					"backup_principal": config.StringVariable(principal),
					"interval":         config.StringVariable(databases.BackupIntervalEvery6Hours),
				},
				ConfigStateChecks: []statecheck.StateCheck{
					sameDatabase.AddStateValue(address+"[0]", tfjsonpath.New("id")),
					statecheck.ExpectKnownValue(address+"[0]", tfjsonpath.New("remote_backup").AtSliceIndex(0).AtMapKey("time_utc"), knownvalue.StringExact("")),
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(stateAddress, "remote_backup.0.interval", databases.BackupIntervalEvery6Hours),
					runRemoteBackup(t, stateAddress, "", bucket),
				),
			},
		},
	})
}
