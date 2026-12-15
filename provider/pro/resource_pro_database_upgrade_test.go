package pro_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/RedisLabs/rediscloud-go-api/service/databases"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/stretchr/testify/require"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/pro"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/utils"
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
	var deleted bool
	api.Handle("GET "+endpoint, func(*http.Request) (any, error) {
		if deleted {
			return nil, testhelpers.NotFound()
		}
		return db, nil
	})
	var upgrades []string
	var updateCount int
	api.Handle("POST "+endpoint+"/upgrade", func(req *http.Request) (any, error) {
		var upgrade databases.UpgradeRedisVersion
		if err := json.NewDecoder(req.Body).Decode(&upgrade); err != nil {
			return nil, err
		}
		upgrades = append(upgrades, redis.StringValue(upgrade.TargetRedisVersion))
		db.RedisVersion = upgrade.TargetRedisVersion
		db.QueryPerformanceFactor = redis.String("Standard")
		db.PublicEndpoint = redis.String("new.example.com:12000")
		db.PrivateEndpoint = redis.String("private.example.com:12000")
		return api.RegisterTask("upgradeDatabase", 42), nil
	})
	api.Handle("PUT "+endpoint, func(req *http.Request) (any, error) {
		var update databases.UpdateDatabase
		if err := json.NewDecoder(req.Body).Decode(&update); err != nil {
			return nil, err
		}
		updateCount++
		db.Name = update.Name
		if redis.StringValue(update.QueryPerformanceFactor) == "2X" {
			db.QueryPerformanceFactor = redis.String("2x")
		}
		return api.RegisterTask("updateDatabase", 42), nil
	})
	tags := func(*http.Request) (any, error) { return map[string]any{"tags": []any{}}, nil }
	api.Handle("GET "+endpoint+"/tags", tags)
	api.Handle("PUT "+endpoint+"/tags", tags)
	api.Handle("DELETE "+endpoint, func(*http.Request) (any, error) {
		deleted = true
		return api.RegisterTask("deleteDatabase", 42), nil
	})

	hcl := utils.GetTestConfig(t, "testdata/pro_database_framework_lifecycle.tf")
	redis74 := config.Variables{"redis_version": config.StringVariable("7.4")}
	redis82 := config.Variables{"redis_version": config.StringVariable("8.2")}
	withModule := config.Variables{
		"redis_version": config.StringVariable("8.2"),
		"modules":       config.SetVariable(config.ObjectVariable(map[string]config.Variable{"name": config.StringVariable("RedisBloom")})),
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testhelpers.FrameworkProviderFactories(testhelpers.NewAPIClient(t, api), pro.NewProDatabaseResource),
		Steps: []resource.TestStep{
			{
				Config: hcl, ConfigVariables: redis74,
				Check: resource.TestCheckResourceAttr(address, "redis_version_actual", "7.4"),
			},
			{
				Config: hcl, ConfigVariables: redis82,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectUnknownValue(address, tfjsonpath.New("redis_version_actual")),
						plancheck.ExpectUnknownValue(address, tfjsonpath.New("public_endpoint")),
						plancheck.ExpectUnknownValue(address, tfjsonpath.New("private_endpoint")),
						plancheck.ExpectUnknownValue(address, tfjsonpath.New("query_performance_factor")),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(address, "id", "10/42"),
					resource.TestCheckResourceAttr(address, "query_performance_factor", "Standard"),
					resource.TestCheckResourceAttr(address, "public_endpoint", "new.example.com:12000"),
					resource.TestCheckResourceAttr(address, "private_endpoint", "private.example.com:12000"),
					resource.TestCheckResourceAttr(address, "redis_version_actual", "8.2"),
				),
			},
			{
				Config: hcl, ConfigVariables: withModule,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.TestCheckResourceAttr(address, "modules.#", "0"),
			},
			{
				Config: hcl, ConfigVariables: redis82,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.TestCheckResourceAttr(address, "modules.#", "0"),
			},
			{ResourceName: address, ImportState: true, ImportStateVerify: true, ConfigVariables: redis82},
			{
				Config: hcl,
				ConfigVariables: config.Variables{
					"redis_version":            config.StringVariable("8.0"),
					"query_performance_factor": config.StringVariable("2X"),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(address, "redis_version", "8.2"),
					resource.TestCheckResourceAttr(address, "redis_version_actual", "8.2"),
					resource.TestCheckResourceAttr(address, "query_performance_factor", "2X"),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
			},
			{
				Config: hcl,
				ConfigVariables: config.Variables{
					"redis_version":            config.StringVariable("8.2"),
					"query_performance_factor": config.StringVariable("2x"),
				},
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
			},
		},
	})
	var observedUpgrades []string
	var observedUpdates int
	api.WithHandlersPaused(func() {
		observedUpgrades = slices.Clone(upgrades)
		observedUpdates = updateCount
	})
	require.Equal(t, []string{"8.2"}, observedUpgrades)
	require.Equal(t, 3, observedUpdates, "creation, version upgrade, and performance-factor update")
}

func TestProDatabaseRemovingRedis7ModulesRequiresReplacement(t *testing.T) {
	const address = "test_subscription_database.db"
	f := newProDatabaseFixture()
	f.db.RedisVersion = redis.String("7.4")
	f.db.Modules = []*databases.Module{{Name: redis.String("RedisBloom")}}
	fixture := config.StaticFile("testdata/pro_database_framework_lifecycle.tf")
	vars := config.Variables{"redis_version": config.StringVariable("7.4")}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testhelpers.FrameworkProviderFactories(testhelpers.NewAPIClient(t, f.api), pro.NewProDatabaseResource),
		Steps: []resource.TestStep{
			{
				ConfigFile:         fixture,
				ConfigVariables:    vars,
				ResourceName:       address,
				ImportState:        true,
				ImportStateId:      "10/42",
				ImportStatePersist: true,
			},
			{
				ConfigFile:         fixture,
				ConfigVariables:    vars,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionDestroyBeforeCreate)},
				},
			},
		},
	})
}

func TestProDatabaseRemoveConfiguredRedis8Modules(t *testing.T) {
	const address = "test_subscription_database.db"
	f := newProDatabaseFixture()
	f.db.RedisVersion = redis.String("8.2")
	f.db.Modules = []*databases.Module{{Name: redis.String("RediSearch")}}
	fixture := config.StaticFile("testdata/pro_database_framework_lifecycle.tf")
	version := config.StringVariable("8.2")
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testhelpers.FrameworkProviderFactories(testhelpers.NewAPIClient(t, f.api), pro.NewProDatabaseResource),
		Steps: []resource.TestStep{
			{
				ConfigFile: fixture,
				ConfigVariables: config.Variables{
					"redis_version": version,
					"modules":       config.SetVariable(config.ObjectVariable(map[string]config.Variable{"name": config.StringVariable("RedisBloom")})),
				},
				Check: resource.TestCheckTypeSetElemNestedAttrs(address, "modules.*", map[string]string{"name": "RedisBloom"}),
			},
			{
				PreConfig: func() {
					f.api.WithHandlersPaused(func() {
						f.updateErr = errors.New("module removal must not update a Redis 8 database")
					})
				},
				ConfigFile:      fixture,
				ConfigVariables: config.Variables{"redis_version": version},
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:             []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

func TestProDatabaseRenameAfterOutOfBandRedis8Upgrade(t *testing.T) {
	const address = "test_subscription_database.db"
	fixture := config.StaticFile("testdata/pro_database_name.tf")
	for _, tc := range []struct {
		name             string
		initial, renamed config.Variables
	}{
		{
			name:    "version omitted",
			initial: config.Variables{"name": config.StringVariable("example")},
			renamed: config.Variables{"name": config.StringVariable("renamed")},
		},
		{
			name:    "older version configured",
			initial: config.Variables{"name": config.StringVariable("example"), "redis_version": config.StringVariable("7.4")},
			renamed: config.Variables{"name": config.StringVariable("renamed"), "redis_version": config.StringVariable("7.4")},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newProDatabaseFixture()
			f.db.RedisVersion = redis.String("7.4")
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testhelpers.FrameworkProviderFactories(testhelpers.NewAPIClient(t, f.api), pro.NewProDatabaseResource),
				Steps: []resource.TestStep{
					{
						ConfigFile:      fixture,
						ConfigVariables: tc.initial,
						Check:           resource.TestCheckResourceAttr(address, "redis_version_actual", "7.4"),
					},
					{
						PreConfig: func() {
							f.api.WithHandlersPaused(func() {
								f.db.RedisVersion = redis.String("8.2")
							})
						},
						ConfigFile:      fixture,
						ConfigVariables: tc.renamed,
						ConfigPlanChecks: resource.ConfigPlanChecks{
							PreApply:             []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate)},
							PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
						},
						Check: resource.ComposeAggregateTestCheckFunc(
							resource.TestCheckResourceAttr(address, "name", "renamed"),
							resource.TestCheckResourceAttr(address, "redis_version_actual", "8.2"),
							resource.TestCheckResourceAttr(address, "modules.#", "0"),
						),
					},
				},
			})
			require.Empty(t, f.snapshot().upgrades)
		})
	}
}
