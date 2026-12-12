package unit_test

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

// Settings Iris computes, by what can change them.
var (
	// A store that is not ready, or that has failed, changes these by itself.
	statusSettings = []string{"state", "failure_message", "failure_occurred_at", "endpoints"}
	// The ownership mode decides where the effective ownership comes from.
	ownershipSettings = []string{"ownership_source", "ownership_enabled"}
	// Iris replaces these as a group and fills in the settings of a group that has none yet.
	summarizationSettings = []string{"summarization_enabled", "summarization_trigger_strategy", "summarization_event_threshold", "summarization_retain_count"}
	exclusionSettings     = []string{"exclusions_enabled", "semantic_exclusions_enabled", "semantic_exclusions_prompt", "built_in_detectors_enabled", "custom_detectors_enabled"}
	// Only the configuration changes these.
	independentSettings = []string{"ownership_mode", "session_summary_enabled", "extraction_interval_seconds"}
)

// plansUnknowns fails when the plan of address leaves any of known to be known after apply, or any
// of unknowns to be known during planning.
type plansUnknowns struct {
	address         string
	known, unknowns []string
}

func (c plansUnknowns) CheckPlan(_ context.Context, req plancheck.CheckPlanRequest, resp *plancheck.CheckPlanResponse) {
	for _, change := range req.Plan.ResourceChanges {
		if change.Address != c.address {
			continue
		}
		unknown, _ := change.Change.AfterUnknown.(map[string]any)
		for _, name := range c.known {
			if unknown[name] == true {
				resp.Error = fmt.Errorf("%s: %s is planned as known after apply", c.address, name)
				return
			}
		}
		for _, name := range c.unknowns {
			if unknown[name] != true {
				resp.Error = fmt.Errorf("%s: %s is planned as known, but its apply can change it", c.address, name)
				return
			}
		}
		return
	}
	resp.Error = fmt.Errorf("%s is not in the plan", c.address)
}

// A rename must not make the settings Iris computes look as if they were about to change, and a
// change that can move a setting must still leave it, and only it, to be known after apply.
func TestIrisPlansKeepComputedSettingsThatNothingChanges(t *testing.T) {
	_, server := newFixture(t)
	const store = "rediscloud_iris_agent_memory.store"
	resource.UnitTest(t, resource.TestCase{Steps: []resource.TestStep{
		{
			ProtoV5ProviderFactories: factories(t),
			ConfigFile:               config.StaticFile("testdata/rename_store.tf"),
			ConfigVariables: config.Variables{
				"iris_url": config.StringVariable(server.URL + "/gateway"),
				"name":     config.StringVariable("before"),
			},
		},
		{
			// Renaming changes nothing that the service computes.
			ProtoV5ProviderFactories: factories(t),
			ConfigFile:               config.StaticFile("testdata/rename_store.tf"),
			ConfigVariables: config.Variables{
				"iris_url": config.StringVariable(server.URL + "/gateway"),
				"name":     config.StringVariable("after"),
			},
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(store, plancheck.ResourceActionUpdate),
				plansUnknowns{
					address: store,
					known:   slices.Concat(statusSettings, ownershipSettings, summarizationSettings, exclusionSettings, independentSettings),
				},
			}},
		},
		{
			// The ownership policy decides where the effective ownership comes from, so only those two can change.
			ProtoV5ProviderFactories: factories(t),
			ConfigFile:               config.StaticFile("testdata/rename_store.tf"),
			ConfigVariables: config.Variables{
				"iris_url":       config.StringVariable(server.URL + "/gateway"),
				"name":           config.StringVariable("after"),
				"ownership_mode": config.StringVariable("STORE_POLICY"),
			},
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(store, plancheck.ResourceActionUpdate),
				plansUnknowns{
					address:  store,
					known:    slices.Concat(statusSettings, summarizationSettings, exclusionSettings, []string{"session_summary_enabled"}),
					unknowns: ownershipSettings,
				},
			}},
		},
		{
			// Iris replaces a summarization group as a whole and fills in the settings of a group that has
			// none yet, so only that group can change.
			ProtoV5ProviderFactories: factories(t),
			ConfigFile:               config.StaticFile("testdata/rename_store.tf"),
			ConfigVariables: config.Variables{
				"iris_url":              config.StringVariable(server.URL + "/gateway"),
				"name":                  config.StringVariable("after"),
				"ownership_mode":        config.StringVariable("STORE_POLICY"),
				"summarization_enabled": config.BoolVariable(false),
			},
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(store, plancheck.ResourceActionUpdate),
				plansUnknowns{
					address:  store,
					known:    slices.Concat(statusSettings, ownershipSettings, exclusionSettings, independentSettings),
					unknowns: []string{"summarization_trigger_strategy", "summarization_event_threshold", "summarization_retain_count"},
				},
			}},
		},
	}})
}
