package acceptance

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/envchecks"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/utils"
)

const address = "rediscloud_iris_agent_memory.test"
const basePath = "/v1/iris/agent-memory/stores/"

type fixture struct {
	api       *client.IrisServiceClient
	name, id  string
	directory string
	// infrastructureDirectory holds the shared subscription and database without the scenario
	// file, so a step can destroy the scenario's resources while their parents remain.
	infrastructureDirectory string
	// externalDatabase is the ID of an existing database that the test uses instead of provisioning
	// a subscription and database, and leaves in place. It is empty when the test provisions them.
	externalDatabase string
}

// assemble copies only the named checked-in files into a fresh directory, so local Terraform
// override files next to them are never loaded.
func assemble(t *testing.T, files ...string) string {
	t.Helper()
	directory := t.TempDir()
	for _, file := range files {
		content, err := os.ReadFile(filepath.Join("testdata", file))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, filepath.Base(file)), content, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return directory
}

func newFixture(t *testing.T, storeConfig string) *fixture {
	t.Helper()
	if os.Getenv("TF_ACC") != "1" {
		t.Skip("live acceptance requires TF_ACC=1")
	}
	endpoint := os.Getenv("REDISULTRA_IRIS_URL")
	if endpoint == "" {
		t.Skip("requires REDISULTRA_IRIS_URL")
	}
	api, err := client.NewIrisServiceClient(client.IrisServiceConfig{URL: endpoint, Token: os.Getenv("REDISCLOUD_IRIS_AGENT_MEMORY_TOKEN"), APIKey: os.Getenv("REDISCLOUD_ACCESS_KEY"), SecretKey: os.Getenv("REDISCLOUD_SECRET_KEY")})
	if err != nil {
		t.Fatal(err)
	}
	// The sweepers recognise test stores by the "<prefix>-iris-acc-" name prefix. The suffix is the
	// short random string the other acceptance tests use, so the database name derived from this one
	// stays well inside the 40-character limit and never needs truncating.
	f := &fixture{api: api, name: utils.TestResourcePrefix() + "-iris-acc-" + acctest.RandString(6)}
	infrastructure := "infrastructure/database.tf"
	if id := os.Getenv("REDISCLOUD_IRIS_DATABASE_ID"); id != "" {
		// Reusing a database for local runs avoids a subscription per test, which an account that
		// already has one cannot have. Terraform reads the variable of external_database.tf from here.
		t.Setenv("TF_VAR_database_id", id)
		f.externalDatabase = id
		infrastructure = "infrastructure/external_database.tf"
	}
	f.directory = assemble(t, infrastructure, storeConfig)
	f.infrastructureDirectory = assemble(t, infrastructure, "infrastructure/name.tf")
	t.Cleanup(func() {
		if f.id != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			err := f.api.Do(ctx, "DELETE", basePath+f.id, map[string][]string{"flush": {"false"}}, nil, nil)
			if err != nil && !client.IrisNotFound(err) {
				t.Errorf("cleanup test store %s: %v", f.id, err)
			}
		}
	})
	return f
}
func (f *fixture) remember(state *terraform.State) error {
	r := state.RootModule().Resources[address]
	if r == nil || r.Primary == nil {
		return fmt.Errorf("store missing from state")
	}
	f.id = r.Primary.ID
	return nil
}
func (f *fixture) remote(ttl int64) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		if err := f.remember(state); err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		var current struct {
			StoreID     string `json:"storeId"`
			State       string `json:"state"`
			ShortMemory struct {
				TTLSeconds int64 `json:"ttlSeconds"`
			} `json:"shortMemory"`
		}
		if err := f.api.Do(ctx, "GET", basePath+f.id, nil, nil, &current); err != nil {
			return err
		}
		if current.StoreID != f.id || current.State != "READY" {
			return fmt.Errorf("unexpected live store identity or readiness")
		}
		if current.ShortMemory.TTLSeconds != ttl {
			return fmt.Errorf("remote TTL did not match %d", ttl)
		}
		return nil
	}
}
func (f *fixture) destroy(state *terraform.State) error {
	if f.id == "" {
		if err := f.remember(state); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	err := f.api.Do(ctx, "GET", basePath+f.id, nil, nil, nil)
	if !client.IrisNotFound(err) {
		if err != nil {
			return fmt.Errorf("verify destruction of store %s: %w", f.id, err)
		}
		return fmt.Errorf("store %s still exists", f.id)
	}
	return nil
}

// removeStore is the explicit final deletion step: it drops the scenario, keeps the shared
// subscription and database, then asks Iris whether the store is gone. CheckDestroy alone is not
// enough, because it runs after the database and subscription are destroyed, so parent cleanup
// could hide a store that was never deleted. f.id must already hold the store's ID.
func (f *fixture) removeStore() resource.TestStep {
	// The database is still there when the store is gone, unless it was never ours to provision.
	check := resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttrSet("rediscloud_essentials_database.test", "db_id"),
		f.destroy,
	)
	if f.externalDatabase != "" {
		check = f.destroy
	}
	return resource.TestStep{
		ConfigDirectory:  config.StaticDirectory(f.infrastructureDirectory),
		ConfigVariables:  config.Variables{"name": config.StringVariable(f.name)},
		ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionDestroy)}},
		Check:            check,
	}
}
func (f *fixture) testCase(t *testing.T, steps []resource.TestStep) resource.TestCase {
	t.Helper()
	preCheck := envchecks.ComposePreChecks(t, testhelpers.PreCheckNoEssentialsSubscription)
	checkDestroy := resource.ComposeTestCheckFunc(f.destroy, testhelpers.CheckEssentialsSubscriptionDestroy)
	if f.externalDatabase != "" {
		// An account that already holds a subscription is the point, and nothing here provisions
		// or removes one.
		preCheck, checkDestroy = envchecks.ComposePreChecks(t), f.destroy
	}
	return resource.TestCase{
		PreCheck:                 preCheck,
		ProtoV5ProviderFactories: testhelpers.ProtoV5ProviderFactories(),
		CheckDestroy:             checkDestroy,
		Steps:                    steps,
	}
}

func TestAccResourceIrisAgentMemory_CRUDI(t *testing.T) {
	f := newFixture(t, "store.tf")
	resource.Test(t, f.testCase(t, []resource.TestStep{
		{ConfigDirectory: config.StaticDirectory(f.directory), ConfigVariables: config.Variables{"name": config.StringVariable(f.name)}, Check: f.remote(86400)},
		// Iris leaves every setting it computes alone on a rename, so renaming a store must plan them as
		// they are and not as "known after apply". The apply then proves that Iris returns the same values.
		{ConfigDirectory: config.StaticDirectory(f.directory), ConfigVariables: config.Variables{"name": config.StringVariable(f.name), "store_name": config.StringVariable(f.name + "-renamed")}, ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
			plancheck.ExpectKnownValue(address, tfjsonpath.New("state"), knownvalue.StringExact("READY")),
			plancheck.ExpectKnownValue(address, tfjsonpath.New("failure_message"), knownvalue.Null()),
			plancheck.ExpectKnownValue(address, tfjsonpath.New("endpoints"), knownvalue.NotNull()),
			plancheck.ExpectKnownValue(address, tfjsonpath.New("ownership_source"), knownvalue.NotNull()),
			plancheck.ExpectKnownValue(address, tfjsonpath.New("summarization_enabled"), knownvalue.NotNull()),
		}}, Check: f.remote(86400)},
		{ConfigDirectory: config.StaticDirectory(f.directory), ConfigVariables: config.Variables{"name": config.StringVariable(f.name), "store_name": config.StringVariable(f.name + "-updated"), "short_ttl": config.IntegerVariable(172800)}, ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate)}}, Check: f.remote(172800)},
		{ConfigDirectory: config.StaticDirectory(f.directory), ConfigVariables: config.Variables{"name": config.StringVariable(f.name), "store_name": config.StringVariable(f.name + "-updated"), "short_ttl": config.IntegerVariable(172800)}, PlanOnly: true},
		{ConfigDirectory: config.StaticDirectory(f.directory), ConfigVariables: config.Variables{"name": config.StringVariable(f.name), "store_name": config.StringVariable(f.name + "-updated"), "short_ttl": config.IntegerVariable(0)}, ExpectError: regexp.MustCompile("Invalid Attribute Value")},
		{ConfigDirectory: config.StaticDirectory(f.directory), ConfigVariables: config.Variables{"name": config.StringVariable(f.name), "store_name": config.StringVariable(f.name + "-updated"), "short_ttl": config.IntegerVariable(172800)}, Check: f.remote(172800)},
		{ConfigDirectory: config.StaticDirectory(f.directory), ConfigVariables: config.Variables{"name": config.StringVariable(f.name), "store_name": config.StringVariable(f.name + "-updated"), "short_ttl": config.IntegerVariable(172800)}, ResourceName: address, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"custom_memory_type"}},
		{ConfigDirectory: config.StaticDirectory(f.directory), ConfigVariables: config.Variables{"name": config.StringVariable(f.name), "store_name": config.StringVariable(f.name + "-updated"), "short_ttl": config.IntegerVariable(172800)}, PreConfig: func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			err := f.api.Do(ctx, "DELETE", basePath+f.id, map[string][]string{"flush": {"false"}}, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
		}, Check: f.remote(172800)},
		f.removeStore(),
	}))
}
func TestAccResourceIrisAgentMemory_Replacement(t *testing.T) {
	f := newFixture(t, "store.tf")
	var previous string
	resource.Test(t, f.testCase(t, []resource.TestStep{
		{ConfigDirectory: config.StaticDirectory(f.directory), ConfigVariables: config.Variables{"name": config.StringVariable(f.name)}, Check: func(s *terraform.State) error {
			if err := f.remote(86400)(s); err != nil {
				return err
			}
			previous = f.id
			return nil
		}},
		{ConfigDirectory: config.StaticDirectory(f.directory), ConfigVariables: config.Variables{"name": config.StringVariable(f.name), "field_type": config.StringVariable("BOOLEAN")}, PlanOnly: true, ExpectNonEmptyPlan: true, ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectResourceAction(address, plancheck.ResourceActionDestroyBeforeCreate)}}},
		{ConfigDirectory: config.StaticDirectory(f.directory), ConfigVariables: config.Variables{"name": config.StringVariable(f.name), "field_type": config.StringVariable("BOOLEAN")}, Check: func(s *terraform.State) error {
			if err := f.remote(86400)(s); err != nil {
				return err
			}
			if f.id == previous {
				return fmt.Errorf("store was not replaced")
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			err := f.api.Do(ctx, "GET", basePath+previous, nil, nil, nil)
			if !client.IrisNotFound(err) {
				return fmt.Errorf("superseded store was not deleted")
			}
			return nil
		}},
		f.removeStore(),
	}))
}
func TestAccResourceIrisAgentMemory_CustomerModels(t *testing.T) {
	llm, embedding := os.Getenv("AGENT_MEMORY_MODEL_API_KEY"), os.Getenv("AGENT_MEMORY_MODEL_API_KEY")
	if llm == "" {
		llm, embedding = os.Getenv("AGENT_MEMORY_LLM_API_KEY"), os.Getenv("AGENT_MEMORY_EMBEDDING_API_KEY")
	}
	if llm == "" || embedding == "" {
		t.Skip("requires AGENT_MEMORY_MODEL_API_KEY (or both legacy LLM and embedding key variables)")
	}
	f := newFixture(t, "store.tf")
	t.Setenv("TF_VAR_customer_models", "true")
	t.Setenv("TF_VAR_llm_api_key", llm)
	t.Setenv("TF_VAR_embedding_api_key", embedding)
	resource.Test(t, f.testCase(t, []resource.TestStep{
		{ConfigDirectory: config.StaticDirectory(f.directory), ConfigVariables: config.Variables{"name": config.StringVariable(f.name)}, Check: f.remote(86400)},
		{ConfigDirectory: config.StaticDirectory(f.directory), ConfigVariables: config.Variables{"name": config.StringVariable(f.name)}, ResourceName: address, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"custom_memory_type", "llm_api_key_version", "embedding_api_key_version"}},
		f.removeStore(),
	}))
}
