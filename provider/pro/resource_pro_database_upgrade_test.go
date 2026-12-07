package pro_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/RedisLabs/rediscloud-go-api/service/databases"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/stretchr/testify/require"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/pro"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
)

func TestProDatabaseRedis8UpgradeWithoutModules(t *testing.T) {
	const address = "test_subscription_database.db"
	const endpoint = "/subscriptions/10/databases/42"
	api := testhelpers.NewFakeAPI()
	db := databases.Database{
		ID: redis.Int(42), Status: redis.String("active"), Protocol: redis.String("redis"),
		DatasetSizeInGB: redis.Float64(1), MemoryLimitInGB: redis.Float64(2), Replication: redis.Bool(true),
		ThroughputMeasurement: &databases.Throughput{By: redis.String("operations-per-second"), Value: redis.Int(1000)},
		DataPersistence:       redis.String("none"), DataEvictionPolicy: redis.String("volatile-lru"),
		Security: &databases.Security{Password: redis.String("generated"), EnableDefaultUser: redis.Bool(true)},
	}
	api.Handle("GET /subscriptions/10", func(*http.Request) (any, error) {
		return map[string]any{"status": "active", "publicEndpointAccess": true}, nil
	})
	api.Handle("POST /subscriptions/10/databases", func(req *http.Request) (any, error) {
		var create databases.CreateDatabase
		if err := json.NewDecoder(req.Body).Decode(&create); err != nil {
			return nil, err
		}
		db.Name, db.RedisVersion = create.Name, create.RedisVersion
		return api.RegisterTask("createDatabase", 42), nil
	})
	api.Handle("GET "+endpoint, func(*http.Request) (any, error) { return db, nil })
	var upgrades []string
	api.Handle("POST "+endpoint+"/upgrade", func(req *http.Request) (any, error) {
		var upgrade databases.UpgradeRedisVersion
		if err := json.NewDecoder(req.Body).Decode(&upgrade); err != nil {
			return nil, err
		}
		upgrades = append(upgrades, redis.StringValue(upgrade.TargetRedisVersion))
		db.RedisVersion = upgrade.TargetRedisVersion
		return api.RegisterTask("upgradeDatabase", 42), nil
	})
	api.Handle("PUT "+endpoint, func(req *http.Request) (any, error) {
		var update databases.UpdateDatabase
		if err := json.NewDecoder(req.Body).Decode(&update); err != nil {
			return nil, err
		}
		db.Name = update.Name
		return api.RegisterTask("updateDatabase", 42), nil
	})
	tags := func(*http.Request) (any, error) { return map[string]any{"tags": []any{}}, nil }
	api.Handle("GET "+endpoint+"/tags", tags)
	api.Handle("PUT "+endpoint+"/tags", tags)
	api.Handle("DELETE "+endpoint, func(*http.Request) (any, error) { return api.RegisterTask("deleteDatabase", 42), nil })

	config := func(version, modules string) string {
		return fmt.Sprintf(`resource "test_subscription_database" "db" {
			subscription_id = 10
			name = "example"
			dataset_size_in_gb = 1
			throughput_measurement_by = "operations-per-second"
			throughput_measurement_value = 1000
			redis_version = %q
			%s
		}`, version, modules)
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV5ProviderFactories: testhelpers.FrameworkProviderFactories(testhelpers.NewAPIClient(t, api), pro.NewProDatabaseResource),
		Steps: []resource.TestStep{
			{
				Config: config("7.4", ""),
				Check:  resource.TestCheckResourceAttr(address, "redis_version_actual", "7.4"),
			},
			{
				Config: config("8.2", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{plancheck.ExpectUnknownValue(address, tfjsonpath.New("redis_version_actual"))},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(address, "id", "10/42"),
					resource.TestCheckResourceAttr(address, "redis_version_actual", "8.2"),
				),
			},
			{
				Config: config("8.2", `modules = [{ name = "RedisBloom" }]`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate)},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.TestCheckTypeSetElemNestedAttrs(address, "modules.*", map[string]string{"name": "RedisBloom"}),
			},
			{
				Config: config("8.2", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate)},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.TestCheckResourceAttr(address, "modules.#", "0"),
			},
			{ResourceName: address, ImportState: true, ImportStateVerify: true},
		},
	})
	require.Equal(t, []string{"8.2"}, upgrades)
}
