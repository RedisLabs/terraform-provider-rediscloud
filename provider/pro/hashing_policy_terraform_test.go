package pro_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"testing"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/RedisLabs/rediscloud-go-api/service/databases"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/stretchr/testify/require"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/pro"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
)

func TestProDatabaseHashingPolicyTerraformCreate(t *testing.T) {
	testCases := []struct {
		name           string
		backendDefault string
		policy         string
		expectedMode   *string
		expectedRules  []string
		expectedState  []string
	}{
		{
			name:           "omitted policy preserves OSS default",
			backendDefault: "redis-oss-hashing",
			policy:         "",
			expectedMode:   nil,
			expectedRules:  nil,
			expectedState:  []string{},
		},
		{
			name:           "null policy preserves OSS default",
			backendDefault: "redis-oss-hashing",
			policy:         "null",
			expectedMode:   nil,
			expectedRules:  nil,
			expectedState:  []string{},
		},
		{
			name:           "empty policy preserves OSS default",
			backendDefault: "redis-oss-hashing",
			policy:         "[]",
			expectedMode:   nil,
			expectedRules:  nil,
			expectedState:  []string{},
		},
		{
			name:           "omitted policy preserves Standard default",
			backendDefault: "default-regex-rules",
			policy:         "",
			expectedMode:   nil,
			expectedRules:  nil,
			expectedState:  []string{},
		},
		{
			name:           "empty policy preserves Standard default",
			backendDefault: "default-regex-rules",
			policy:         "[]",
			expectedMode:   nil,
			expectedRules:  nil,
			expectedState:  []string{},
		},
		{
			name:           "custom rules override OSS default",
			backendDefault: "redis-oss-hashing",
			policy:         `["^order:(?<tag>[0-9]+):.*$","(?<tag>.*)"]`,
			expectedMode:   redis.String("custom-regex-rules"),
			expectedRules:  []string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`},
			expectedState:  []string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`},
		},
		{
			name:           "explicit built-in rules override OSS default",
			backendDefault: "redis-oss-hashing",
			policy:         `[".*\\{(?<tag>.*)\\}.*","(?<tag>.*)"]`,
			expectedMode:   redis.String("default-regex-rules"),
			expectedRules:  []string{`.*\{(?<tag>.*)\}.*`, `(?<tag>.*)`},
			expectedState:  []string{`.*\{(?<tag>.*)\}.*`, `(?<tag>.*)`},
		},
		{
			name:           "custom rule order is preserved",
			backendDefault: "redis-oss-hashing",
			policy:         `["^user:(?<tag>[0-9]+):.*$","^order:(?<tag>[0-9]+):.*$","(?<tag>.*)"]`,
			expectedMode:   redis.String("custom-regex-rules"),
			expectedRules:  []string{`^user:(?<tag>[0-9]+):.*$`, `^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`},
			expectedState:  []string{`^user:(?<tag>[0-9]+):.*$`, `^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`},
		},
	}

	for _, test := range testCases {
		t.Run(test.name, func(t *testing.T) {
			fixture := newHashingPolicyAPI(test.backendDefault, "", nil, true)
			resource.UnitTest(t, resource.TestCase{
				ProviderFactories: hashingPolicyProviderFactories(t, fixture),
				Steps: []resource.TestStep{
					{
						Config: hashingPolicyTerraformConfig("example", test.policy),
						Check:  checkHashingPolicyState(test.expectedState),
					},
				},
			})
			fixture.fake.WithHandlersPaused(func() {
				require.Len(t, fixture.createRequests, 1)
				if test.expectedMode == nil {
					require.NotContains(t, fixture.createRequests[0], "shardingType")
					require.Equal(t, test.backendDefault, fixture.mode)
				} else {
					require.Equal(t, *test.expectedMode, fixture.createRequests[0]["shardingType"])
					require.Equal(t, *test.expectedMode, fixture.mode)
				}
				require.NotContains(t, fixture.createRequests[0], "regexRules")
				require.Len(t, fixture.updateRequests, 1)
				assertHashingPolicyRequest(t, fixture.updateRequests[0], test.expectedRules)
			})
		})
	}
}

func TestProDatabaseHashingPolicyTerraformUpdate(t *testing.T) {
	testCases := []struct {
		name                 string
		initialMode          string
		initialRules         []string
		customHashingEnabled bool
		policy               string
		expectedRules        []string
		expectedState        []string
	}{
		{
			name:                 "unchanged custom policy is omitted from unrelated update",
			initialMode:          "custom-regex-rules",
			initialRules:         []string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`},
			customHashingEnabled: true,
			policy:               `["^order:(?<tag>[0-9]+):.*$", "(?<tag>.*)"]`,
			expectedRules:        nil,
			expectedState:        []string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`},
		},
		{
			name:                 "custom rules can change with custom feature disabled",
			initialMode:          "custom-regex-rules",
			initialRules:         []string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`},
			customHashingEnabled: false,
			policy:               `["^user:(?<tag>[0-9]+):.*$","(?<tag>.*)"]`,
			expectedRules:        []string{`^user:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`},
			expectedState:        []string{`^user:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`},
		},
		{
			name:                 "explicit built-in pair remains configured",
			initialMode:          "custom-regex-rules",
			initialRules:         []string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`},
			customHashingEnabled: false,
			policy:               `[".*\\{(?<tag>.*)\\}.*","(?<tag>.*)"]`,
			expectedRules:        []string{`.*\{(?<tag>.*)\}.*`, `(?<tag>.*)`},
			expectedState:        []string{`.*\{(?<tag>.*)\}.*`, `(?<tag>.*)`},
		},
		{
			name:                 "empty OSS policy stays OSS",
			initialMode:          "redis-oss-hashing",
			initialRules:         nil,
			customHashingEnabled: true,
			policy:               "[]",
			expectedRules:        nil,
			expectedState:        []string{},
		},
		{
			name:                 "empty Standard policy stays Standard",
			initialMode:          "default-regex-rules",
			initialRules:         []string{`.*\{(?<tag>.*)\}.*`, `(?<tag>.*)`},
			customHashingEnabled: true,
			policy:               "[]",
			expectedRules:        nil,
			expectedState:        []string{},
		},
		{
			name:                 "Standard can become custom with feature enabled",
			initialMode:          "default-regex-rules",
			initialRules:         []string{`.*\{(?<tag>.*)\}.*`, `(?<tag>.*)`},
			customHashingEnabled: true,
			policy:               `["^order:(?<tag>[0-9]+):.*$","(?<tag>.*)"]`,
			expectedRules:        []string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`},
			expectedState:        []string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`},
		},
	}

	for _, test := range testCases {
		t.Run(test.name, func(t *testing.T) {
			fixture := newHashingPolicyAPI("redis-oss-hashing", test.initialMode, test.initialRules, test.customHashingEnabled)
			resource.UnitTest(t, resource.TestCase{
				ProviderFactories: hashingPolicyProviderFactories(t, fixture),
				Steps: []resource.TestStep{
					{
						Config:             hashingPolicyTerraformConfig("example", ""),
						ResourceName:       "rediscloud_subscription_database.example",
						ImportState:        true,
						ImportStateId:      "123/456",
						ImportStatePersist: true,
					},
					{
						Config: hashingPolicyTerraformConfig("renamed", test.policy),
						ConfigPlanChecks: resource.ConfigPlanChecks{
							PreApply: []plancheck.PlanCheck{
								plancheck.ExpectResourceAction("rediscloud_subscription_database.example", plancheck.ResourceActionUpdate),
							},
						},
						Check: resource.ComposeAggregateTestCheckFunc(
							resource.TestCheckResourceAttr("rediscloud_subscription_database.example", "id", "123/456"),
							checkHashingPolicyState(test.expectedState),
						),
					},
				},
			})
			fixture.fake.WithHandlersPaused(func() {
				require.Empty(t, fixture.createRequests)
				require.Len(t, fixture.updateRequests, 1)
				require.NotContains(t, fixture.updateRequests[0], "shardingType")
				assertHashingPolicyRequest(t, fixture.updateRequests[0], test.expectedRules)
			})
		})
	}
}

func TestProDatabaseHashingPolicyTerraformIgnoreChanges(t *testing.T) {
	fixture := newHashingPolicyAPI("redis-oss-hashing", "custom-regex-rules", []string{`^keep:(?<tag>.*)$`, `^before:(?<tag>.*)$`}, true)
	resource.UnitTest(t, resource.TestCase{
		ProviderFactories: hashingPolicyProviderFactories(t, fixture),
		Steps: []resource.TestStep{
			{
				Config:             hashingPolicyTerraformConfig("example", `["^keep:(?<tag>.*)$", "^before:(?<tag>.*)$"]`),
				ResourceName:       "rediscloud_subscription_database.example",
				ImportState:        true,
				ImportStateId:      "123/456",
				ImportStatePersist: true,
			},
			{
				Config: `
resource "rediscloud_subscription_database" "example" {
  subscription_id              = 123
  name                         = "example"
  dataset_size_in_gb           = 1
  throughput_measurement_by    = "operations-per-second"
  throughput_measurement_value = 1000
  hashing_policy               = ["^ignored:(?<tag>.*)$", "^after:(?<tag>.*)$"]

  lifecycle {
    ignore_changes = [hashing_policy[0]]
  }
}
`,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("rediscloud_subscription_database.example", plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue("rediscloud_subscription_database.example", tfjsonpath.New("hashing_policy"), knownvalue.ListExact([]knownvalue.Check{
							knownvalue.StringExact(`^keep:(?<tag>.*)$`),
							knownvalue.StringExact(`^after:(?<tag>.*)$`),
						})),
					},
				},
				Check: checkHashingPolicyState([]string{`^keep:(?<tag>.*)$`, `^after:(?<tag>.*)$`}),
			},
		},
	})
	fixture.fake.WithHandlersPaused(func() {
		require.Empty(t, fixture.createRequests)
		require.Len(t, fixture.updateRequests, 1)
		require.NotContains(t, fixture.updateRequests[0], "shardingType")
		assertHashingPolicyRequest(t, fixture.updateRequests[0], []string{`^keep:(?<tag>.*)$`, `^after:(?<tag>.*)$`})
	})
}

func TestProDatabaseHashingPolicyTerraformLegacyEmptyConfig(t *testing.T) {
	fixture := newHashingPolicyAPI("redis-oss-hashing", "custom-regex-rules", []string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`}, true)
	resource.UnitTest(t, resource.TestCase{
		ProviderFactories: hashingPolicyProviderFactories(t, fixture),
		Steps: []resource.TestStep{
			{
				// A nonempty policy in state and [] in configuration do not establish a new request to reset the policy.
				Config:             hashingPolicyTerraformConfig("example", "[]"),
				ResourceName:       "rediscloud_subscription_database.example",
				ImportState:        true,
				ImportStateId:      "123/456",
				ImportStatePersist: true,
			},
			{
				Config:             hashingPolicyTerraformConfig("example", "[]"),
				ExpectNonEmptyPlan: true,
				Check:              checkHashingPolicyState([]string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`}),
			},
			{
				Config:             hashingPolicyTerraformConfig("renamed", "[]"),
				ExpectNonEmptyPlan: true,
				Check:              checkHashingPolicyState([]string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`}),
			},
		},
	})
	fixture.fake.WithHandlersPaused(func() {
		require.Empty(t, fixture.createRequests)
		require.Equal(t, "custom-regex-rules", fixture.mode)
		require.Len(t, fixture.updateRequests, 2)
		assertHashingPolicyRequest(t, fixture.updateRequests[0], nil)
		assertHashingPolicyRequest(t, fixture.updateRequests[1], nil)
	})
}

func TestProDatabaseHashingPolicyTerraformSavedRenamePlan(t *testing.T) {
	fixture := newHashingPolicyAPI("redis-oss-hashing", "custom-regex-rules", []string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`}, true)
	resource.UnitTest(t, resource.TestCase{
		ProviderFactories: hashingPolicyProviderFactories(t, fixture),
		Steps: []resource.TestStep{
			{
				Config:             hashingPolicyTerraformConfig("example", ""),
				ResourceName:       "rediscloud_subscription_database.example",
				ImportState:        true,
				ImportStateId:      "123/456",
				ImportStatePersist: true,
			},
			{
				PreConfig: func() {
					fixture.fake.WithHandlersPaused(func() {
						fixture.mode = "default-regex-rules"
						fixture.storeDatabase("example", []string{`.*\{(?<tag>.*)\}.*`, `(?<tag>.*)`})
					})
				},
				Config: hashingPolicyTerraformConfig("renamed", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("rediscloud_subscription_database.example", plancheck.ResourceActionUpdate),
						hashingPolicyPlanCheckFunc(func(_ context.Context, req plancheck.CheckPlanRequest, _ *plancheck.CheckPlanResponse) {
							require.Len(t, req.Plan.ResourceChanges, 1)
							change := req.Plan.ResourceChanges[0].Change
							before := change.Before.(map[string]any)
							after := change.After.(map[string]any)
							require.Equal(t, []any{`.*\{(?<tag>.*)\}.*`, `(?<tag>.*)`}, before["hashing_policy"])
							require.Equal(t, before["hashing_policy"], after["hashing_policy"])
							require.Equal(t, "example", before["name"])
							require.Equal(t, "renamed", after["name"])

							// PreApply runs after saving the plan, so this policy must not be overwritten by the rename.
							fixture.fake.WithHandlersPaused(func() {
								fixture.mode = "custom-regex-rules"
								fixture.storeDatabase("example", []string{`^user:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`})
							})
						}),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("rediscloud_subscription_database.example", "name", "renamed"),
					checkHashingPolicyState([]string{`^user:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`}),
				),
			},
		},
	})
	fixture.fake.WithHandlersPaused(func() {
		require.Empty(t, fixture.createRequests)
		require.Equal(t, "custom-regex-rules", fixture.mode)
		require.Len(t, fixture.updateRequests, 1)
		assertHashingPolicyRequest(t, fixture.updateRequests[0], nil)
	})
}

func TestProDatabaseHashingPolicyTerraformConfiguredPolicyReconcilesDrift(t *testing.T) {
	fixture := newHashingPolicyAPI("redis-oss-hashing", "custom-regex-rules", []string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`}, true)
	resource.UnitTest(t, resource.TestCase{
		ProviderFactories: hashingPolicyProviderFactories(t, fixture),
		Steps: []resource.TestStep{
			{
				Config:             hashingPolicyTerraformConfig("example", `["^order:(?<tag>[0-9]+):.*$", "(?<tag>.*)"]`),
				ResourceName:       "rediscloud_subscription_database.example",
				ImportState:        true,
				ImportStateId:      "123/456",
				ImportStatePersist: true,
			},
			{
				PreConfig: func() {
					fixture.fake.WithHandlersPaused(func() {
						fixture.storeDatabase("example", []string{`^user:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`})
					})
				},
				Config: hashingPolicyTerraformConfig("example", `["^order:(?<tag>[0-9]+):.*$", "(?<tag>.*)"]`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("rediscloud_subscription_database.example", plancheck.ResourceActionUpdate),
					},
				},
				Check: checkHashingPolicyState([]string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`}),
			},
		},
	})
	fixture.fake.WithHandlersPaused(func() {
		require.Empty(t, fixture.createRequests)
		require.Len(t, fixture.updateRequests, 1)
		assertHashingPolicyRequest(t, fixture.updateRequests[0], []string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`})
	})
}

type hashingPolicyPlanCheckFunc func(context.Context, plancheck.CheckPlanRequest, *plancheck.CheckPlanResponse)

func (f hashingPolicyPlanCheckFunc) CheckPlan(ctx context.Context, req plancheck.CheckPlanRequest, resp *plancheck.CheckPlanResponse) {
	f(ctx, req, resp)
}

func TestProDatabaseHashingPolicyTerraformRejectedUpdate(t *testing.T) {
	testCases := []struct {
		name                 string
		initialMode          string
		initialRules         []string
		customHashingEnabled bool
		policy               string
		expectedRules        []string
		expectedError        *regexp.Regexp
	}{
		{
			name:                 "Standard cannot become custom with feature disabled",
			initialMode:          "default-regex-rules",
			initialRules:         []string{`.*\{(?<tag>.*)\}.*`, `(?<tag>.*)`},
			customHashingEnabled: false,
			policy:               `["^order:(?<tag>[0-9]+):.*$", "(?<tag>.*)"]`,
			expectedRules:        []string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`},
			expectedError:        regexp.MustCompile("DATABASE_REGEX_RULES_CHANGES_BLOCKED"),
		},
		{
			name:                 "OSS rejects custom rules without replacement",
			initialMode:          "redis-oss-hashing",
			customHashingEnabled: true,
			policy:               `["^order:(?<tag>[0-9]+):.*$", "(?<tag>.*)"]`,
			expectedRules:        []string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`},
			expectedError:        regexp.MustCompile("DATABASE_SHARDING_TYPE_IS_IMMUTABLE"),
		},
	}
	for _, test := range testCases {
		t.Run(test.name, func(t *testing.T) {
			fixture := newHashingPolicyAPI("redis-oss-hashing", test.initialMode, test.initialRules, test.customHashingEnabled)
			resource.UnitTest(t, resource.TestCase{
				ProviderFactories: hashingPolicyProviderFactories(t, fixture),
				Steps: []resource.TestStep{
					{
						Config:             hashingPolicyTerraformConfig("example", ""),
						ResourceName:       "rediscloud_subscription_database.example",
						ImportState:        true,
						ImportStateId:      "123/456",
						ImportStatePersist: true,
					},
					{
						Config: hashingPolicyTerraformConfig("renamed", test.policy),
						ConfigPlanChecks: resource.ConfigPlanChecks{
							PreApply: []plancheck.PlanCheck{
								plancheck.ExpectResourceAction("rediscloud_subscription_database.example", plancheck.ResourceActionUpdate),
							},
						},
						ExpectError: test.expectedError,
					},
				},
			})
			fixture.fake.WithHandlersPaused(func() {
				require.Empty(t, fixture.createRequests)
				require.Len(t, fixture.updateRequests, 1)
				require.NotContains(t, fixture.updateRequests[0], "shardingType")
				assertHashingPolicyRequest(t, fixture.updateRequests[0], test.expectedRules)
				require.Nil(t, fixture.database, "Terraform must still manage and clean up the database after a rejected update")
			})
		})
	}
}

func TestProDatabaseHashingPolicyTerraformReplacement(t *testing.T) {
	testCases := []struct {
		name            string
		policyAttribute string
	}{
		{name: "omission preserves backend default"},
		{name: "explicit empty list preserves backend default", policyAttribute: "hashing_policy = []"},
	}
	for _, test := range testCases {
		t.Run(test.name, func(t *testing.T) {
			fixture := newHashingPolicyAPI("redis-oss-hashing", "custom-regex-rules", []string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`}, true)
			resource.UnitTest(t, resource.TestCase{
				ProviderFactories: hashingPolicyProviderFactories(t, fixture),
				Steps: []resource.TestStep{
					{
						Config:             hashingPolicyTerraformConfig("example", ""),
						ResourceName:       "rediscloud_subscription_database.example",
						ImportState:        true,
						ImportStateId:      "123/456",
						ImportStatePersist: true,
					},
					{
						Config: fmt.Sprintf(`
resource "rediscloud_subscription_database" "example" {
  subscription_id              = 123
  name                         = "example"
  dataset_size_in_gb           = 1
  throughput_measurement_by    = "operations-per-second"
  throughput_measurement_value = 1000
  port                         = 10001
  %s
}
`, test.policyAttribute),
						ConfigPlanChecks: resource.ConfigPlanChecks{
							PreApply: []plancheck.PlanCheck{
								plancheck.ExpectResourceAction("rediscloud_subscription_database.example", plancheck.ResourceActionDestroyBeforeCreate),
							},
						},
						Check: resource.ComposeAggregateTestCheckFunc(
							resource.TestCheckResourceAttr("rediscloud_subscription_database.example", "port", "10001"),
							checkHashingPolicyState([]string{}),
						),
					},
				},
			})
			fixture.fake.WithHandlersPaused(func() {
				require.Len(t, fixture.createRequests, 1)
				require.NotContains(t, fixture.createRequests[0], "shardingType")
				require.NotContains(t, fixture.createRequests[0], "regexRules")
				require.Equal(t, float64(10001), fixture.createRequests[0]["port"])
				require.Len(t, fixture.updateRequests, 1)
				assertHashingPolicyRequest(t, fixture.updateRequests[0], nil)
				require.Equal(t, "redis-oss-hashing", fixture.mode)
			})
		})
	}
}

func TestProDatabaseHashingPolicyTerraformLifecycle(t *testing.T) {
	fixture := newHashingPolicyAPI("redis-oss-hashing", "", nil, true)
	resource.UnitTest(t, resource.TestCase{
		ProviderFactories: hashingPolicyProviderFactories(t, fixture),
		Steps: []resource.TestStep{
			{
				Config: hashingPolicyTerraformConfig("example", `["^order:(?<tag>[0-9]+):.*$", "(?<tag>.*)"]`),
				Check:  checkHashingPolicyState([]string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`}),
			},
			{
				ResourceName: "rediscloud_subscription_database.example",
				ImportState:  true, ImportStateVerify: true,
			},
			{
				Config: hashingPolicyTerraformConfig("omitted", ""),
				Check:  checkHashingPolicyState([]string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`}),
			},
			{
				Config: hashingPolicyTerraformConfig("null", "null"),
				Check:  checkHashingPolicyState([]string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`}),
			},
			{
				Config: hashingPolicyTerraformConfig("explicit-defaults", `[".*\\{(?<tag>.*)\\}.*", "(?<tag>.*)"]`),
				Check:  checkHashingPolicyState([]string{`.*\{(?<tag>.*)\}.*`, `(?<tag>.*)`}),
			},
			{
				Config: hashingPolicyTerraformConfig("unchanged-defaults", `[".*\\{(?<tag>.*)\\}.*", "(?<tag>.*)"]`),
				Check:  checkHashingPolicyState([]string{`.*\{(?<tag>.*)\}.*`, `(?<tag>.*)`}),
			},
			{
				Config: hashingPolicyTerraformConfig("omitted-defaults", ""),
				Check:  checkHashingPolicyState([]string{`.*\{(?<tag>.*)\}.*`, `(?<tag>.*)`}),
			},
			{
				Config: hashingPolicyTerraformConfig("null-defaults", "null"),
				Check:  checkHashingPolicyState([]string{`.*\{(?<tag>.*)\}.*`, `(?<tag>.*)`}),
			},
			{
				Config: hashingPolicyTerraformConfig("empty-defaults", "[]"),
				Check:  checkHashingPolicyState([]string{}),
			},
			{
				Config: hashingPolicyTerraformConfig("empty-defaults", "[]"), PlanOnly: true,
			},
			{
				ResourceName: "rediscloud_subscription_database.example", ImportState: true, ImportStateVerify: true,
			},
		},
	})
	fixture.fake.WithHandlersPaused(func() {
		require.Len(t, fixture.createRequests, 1)
		require.Equal(t, "custom-regex-rules", fixture.createRequests[0]["shardingType"])
		require.Len(t, fixture.updateRequests, 8)
		assertHashingPolicyRequest(t, fixture.updateRequests[0], []string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`})
		assertHashingPolicyRequest(t, fixture.updateRequests[1], nil)
		assertHashingPolicyRequest(t, fixture.updateRequests[2], nil)
		assertHashingPolicyRequest(t, fixture.updateRequests[3], []string{`.*\{(?<tag>.*)\}.*`, `(?<tag>.*)`})
		assertHashingPolicyRequest(t, fixture.updateRequests[4], nil)
		assertHashingPolicyRequest(t, fixture.updateRequests[5], nil)
		assertHashingPolicyRequest(t, fixture.updateRequests[6], nil)
		assertHashingPolicyRequest(t, fixture.updateRequests[7], nil)
	})
}

func TestProDatabaseHashingPolicyTerraformUnknownAtPlan(t *testing.T) {
	fixture := newHashingPolicyAPI("redis-oss-hashing", "", nil, true)
	resource.UnitTest(t, resource.TestCase{
		ProviderFactories: hashingPolicyProviderFactories(t, fixture),
		Steps: []resource.TestStep{
			{
				Config: `
resource "terraform_data" "rules" {
  input = ["^order:(?<tag>[0-9]+):.*$", "(?<tag>.*)"]
}
` + hashingPolicyTerraformConfig("example", "terraform_data.rules.output"),
				Check: resource.TestCheckResourceAttr("rediscloud_subscription_database.example", "hashing_policy.0", `^order:(?<tag>[0-9]+):.*$`),
			},
		},
	})
	fixture.fake.WithHandlersPaused(func() {
		require.Len(t, fixture.createRequests, 1)
		require.Equal(t, "custom-regex-rules", fixture.createRequests[0]["shardingType"])
		require.Len(t, fixture.updateRequests, 1)
		assertHashingPolicyRequest(t, fixture.updateRequests[0], []string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`})
	})
}

// hashingPolicyProviderFactories connects the real SDK resource to an in-memory API for Terraform CLI tests.
func hashingPolicyProviderFactories(t *testing.T, fixture *hashingPolicyAPI) map[string]func() (*schema.Provider, error) {
	t.Helper()
	return map[string]func() (*schema.Provider, error){
		"rediscloud": func() (*schema.Provider, error) {
			api := testhelpers.NewAPIClient(t, fixture.fake)
			return &schema.Provider{
				ResourcesMap: map[string]*schema.Resource{"rediscloud_subscription_database": pro.ResourceRedisCloudProDatabase()},
				ConfigureContextFunc: func(context.Context, *schema.ResourceData) (interface{}, diag.Diagnostics) {
					return api, nil
				},
			}, nil
		},
	}
}

func hashingPolicyTerraformConfig(name, policy string) string {
	attribute := ""
	if policy != "" {
		attribute = "hashing_policy = " + policy
	}
	return fmt.Sprintf(`
resource "rediscloud_subscription_database" "example" {
  subscription_id              = 123
  name                         = %q
  dataset_size_in_gb           = 1
  throughput_measurement_by    = "operations-per-second"
  throughput_measurement_value = 1000
  %s
}
`, name, attribute)
}

func checkHashingPolicyState(rules []string) resource.TestCheckFunc {
	checks := []resource.TestCheckFunc{
		resource.TestCheckResourceAttr("rediscloud_subscription_database.example", "hashing_policy.#", strconv.Itoa(len(rules))),
	}
	for i, rule := range rules {
		checks = append(checks, resource.TestCheckResourceAttr("rediscloud_subscription_database.example", fmt.Sprintf("hashing_policy.%d", i), rule))
	}
	return resource.ComposeAggregateTestCheckFunc(checks...)
}

func assertHashingPolicyRequest(t *testing.T, request map[string]any, expected []string) {
	t.Helper()
	if expected == nil {
		require.NotContains(t, request, "regexRules")
		return
	}
	body, err := json.Marshal(expected)
	require.NoError(t, err)
	actual, err := json.Marshal(request["regexRules"])
	require.NoError(t, err)
	require.JSONEq(t, string(body), string(actual))
}

// hashingPolicyAPI models creation defaults and the API's regex-mode update restrictions.
type hashingPolicyAPI struct {
	fake                 *testhelpers.FakeAPI
	defaultMode          string
	mode                 string
	customHashingEnabled bool
	database             *databases.Database
	createRequests       []map[string]any
	updateRequests       []map[string]any
}

func newHashingPolicyAPI(defaultMode, existingMode string, rules []string, customHashingEnabled bool) *hashingPolicyAPI {
	a := &hashingPolicyAPI{
		fake: testhelpers.NewFakeAPI(), defaultMode: defaultMode, mode: existingMode,
		customHashingEnabled: customHashingEnabled,
	}
	if existingMode != "" {
		a.storeDatabase("example", rules)
	}
	a.fake.Handle("GET /subscriptions/123", func(_ *http.Request) (any, error) {
		return map[string]any{"id": 123, "status": "active", "publicEndpointAccess": true}, nil
	})
	a.fake.Handle("POST /subscriptions/123/databases", a.create)
	a.fake.Handle("PUT /subscriptions/123/databases/456", a.update)
	a.fake.Handle("GET /subscriptions/123/databases/456", func(_ *http.Request) (any, error) {
		if a.database == nil {
			return nil, testhelpers.NotFound()
		}
		return a.database, nil
	})
	a.fake.Handle("DELETE /subscriptions/123/databases/456", func(_ *http.Request) (any, error) {
		a.database = nil
		return a.fake.RegisterTask("databaseDelete", 456), nil
	})
	a.fake.Handle("GET /subscriptions/123/databases/456/tags", func(_ *http.Request) (any, error) {
		return map[string]any{"tags": []any{}}, nil
	})
	a.fake.Handle("PUT /subscriptions/123/databases/456/tags", func(_ *http.Request) (any, error) {
		return map[string]any{}, nil
	})
	return a
}

func (a *hashingPolicyAPI) storeDatabase(name string, rules []string) {
	regexRules := make([]*databases.RegexRule, len(rules))
	for i, rule := range rules {
		regexRules[i] = &databases.RegexRule{Ordinal: i, Pattern: rule}
	}
	a.database = &databases.Database{
		ID: redis.Int(456), Name: redis.String(name), Status: redis.String("active"), Protocol: redis.String("redis"),
		DatasetSizeInGB: redis.Float64(1), DataPersistence: redis.String("none"), DataEvictionPolicy: redis.String("volatile-lru"),
		Replication: redis.Bool(false), SupportOSSClusterAPI: redis.Bool(false), RespVersion: redis.String("resp2"),
		ThroughputMeasurement: &databases.Throughput{By: redis.String("operations-per-second"), Value: redis.Int(1000)},
		Clustering:            &databases.Clustering{RegexRules: regexRules},
		Security: &databases.Security{
			Password:                redis.String("generated-password"),
			EnableTls:               redis.Bool(false),
			EnableDefaultUser:       redis.Bool(true),
			TLSClientAuthentication: redis.Bool(false),
			SSLClientAuthentication: redis.Bool(false),
			SourceIPs:               []*string{redis.String("0.0.0.0/0")},
		},
	}
}

func (a *hashingPolicyAPI) create(r *http.Request) (any, error) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return nil, err
	}
	a.createRequests = append(a.createRequests, body)
	a.mode = a.defaultMode
	if mode, ok := body["shardingType"].(string); ok {
		a.mode = mode
	}
	var rules []string
	if a.mode != "redis-oss-hashing" {
		rules = []string{`.*\{(?<tag>.*)\}.*`, `(?<tag>.*)`}
	}
	a.storeDatabase(body["name"].(string), rules)
	a.database.Replication = redis.Bool(body["replication"].(bool))
	return a.fake.RegisterTask("databaseCreate", 456), nil
}

func (a *hashingPolicyAPI) update(r *http.Request) (any, error) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return nil, err
	}
	a.updateRequests = append(a.updateRequests, body)
	if configured, ok := body["regexRules"].([]any); ok {
		if a.mode == "redis-oss-hashing" {
			return nil, testhelpers.StatusError{Code: http.StatusBadRequest, Body: map[string]any{"description": "DATABASE_SHARDING_TYPE_IS_IMMUTABLE"}}
		}
		rules := make([]string, len(configured))
		for i, rule := range configured {
			rules[i] = rule.(string)
		}
		mode := "custom-regex-rules"
		if len(rules) == 2 && rules[0] == `.*\{(?<tag>.*)\}.*` && rules[1] == `(?<tag>.*)` {
			mode = "default-regex-rules"
		}
		if mode == "custom-regex-rules" && a.mode != mode && !a.customHashingEnabled {
			return nil, testhelpers.StatusError{Code: http.StatusBadRequest, Body: map[string]any{"description": "DATABASE_REGEX_RULES_CHANGES_BLOCKED"}}
		}
		a.mode = mode
		a.storeDatabase(body["name"].(string), rules)
	} else {
		a.database.Name = redis.String(body["name"].(string))
	}
	a.database.Replication = redis.Bool(body["replication"].(bool))
	return a.fake.RegisterTask("databaseUpdate", 456), nil
}
