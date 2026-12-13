package unit_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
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
	ownershipSettings = []string{"ownership"}
	// What Iris derives from the mode, and so can differ when the mode changes.
	derivedOwnership = []string{"ownership.enabled", "ownership.source"}
	// Iris replaces these as a group and fills in the settings of a group that has none yet.
	summarizationSettings = []string{"summarization"}
	exclusionSettings     = []string{"exclusions"}
	// Only the configuration changes these.
	independentSettings = []string{"session_summary_enabled", "extraction_interval_seconds"}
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
		for _, name := range c.known {
			if hasUnknown(change.Change.AfterUnknown, strings.Split(name, ".")) {
				resp.Error = fmt.Errorf("%s: %s is planned as known after apply (after_unknown: %v)", c.address, name, subtree(change.Change.AfterUnknown, strings.Split(name, ".")))
				return
			}
		}
		for _, name := range c.unknowns {
			if !hasUnknown(change.Change.AfterUnknown, strings.Split(name, ".")) {
				resp.Error = fmt.Errorf("%s: %s is planned as known, but its apply can change it", c.address, name)
				return
			}
		}
		return
	}
	resp.Error = fmt.Errorf("%s is not in the plan", c.address)
}

// subtree returns the part of a plan's after_unknown tree at a dotted path, for error messages.
func subtree(tree any, path []string) any {
	for _, name := range path {
		node, ok := tree.(map[string]any)
		if !ok {
			return tree
		}
		tree = node[name]
	}
	return tree
}

// hasUnknown reports whether anything at the dotted path of a plan's after_unknown tree is unknown.
// Terraform marks an unknown value as true, and an object that holds unknown values as a map of them.
func hasUnknown(tree any, path []string) bool {
	if len(path) > 0 {
		node, ok := tree.(map[string]any)
		if !ok {
			return false
		}
		return hasUnknown(node[path[0]], path[1:])
	}
	switch value := tree.(type) {
	case bool:
		return value
	case map[string]any:
		for _, child := range value {
			if hasUnknown(child, nil) {
				return true
			}
		}
	case []any:
		for _, child := range value {
			if hasUnknown(child, nil) {
				return true
			}
		}
	}
	return false
}

// A rename must not make the settings Iris computes look as if they were about to change, and a
// change that can move a setting must still leave it, and only it, to be known after apply.
func TestIrisPlansKeepComputedSettingsThatNothingChanges(t *testing.T) {
	_, server := newFixture(t)
	const store = "rediscloud_iris_agent_memory.store"
	resource.UnitTest(t, resource.TestCase{Steps: []resource.TestStep{
		{
			ProtoV6ProviderFactories: factories(t),
			ConfigFile:               config.StaticFile("testdata/rename_store.tf"),
			ConfigVariables: config.Variables{
				"iris_url": config.StringVariable(server.URL + "/gateway"),
				"name":     config.StringVariable("before"),
			},
		},
		{
			// Renaming changes nothing that the service computes.
			ProtoV6ProviderFactories: factories(t),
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
			ProtoV6ProviderFactories: factories(t),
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
					known:    slices.Concat(statusSettings, summarizationSettings, exclusionSettings, []string{"session_summary_enabled", "ownership.mode"}),
					unknowns: derivedOwnership,
				},
			}},
		},
		{
			// Once the store has an ownership policy, a different mode still leaves what follows from it to the apply.
			ProtoV6ProviderFactories: factories(t),
			ConfigFile:               config.StaticFile("testdata/rename_store.tf"),
			ConfigVariables: config.Variables{
				"iris_url":       config.StringVariable(server.URL + "/gateway"),
				"name":           config.StringVariable("after"),
				"ownership_mode": config.StringVariable("ENABLED"),
			},
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(store, plancheck.ResourceActionUpdate),
				plansUnknowns{
					address:  store,
					known:    slices.Concat(statusSettings, summarizationSettings, exclusionSettings, []string{"session_summary_enabled", "ownership.mode"}),
					unknowns: derivedOwnership,
				},
			}},
		},
		{
			// Iris replaces a summarization group as a whole and fills in the settings of a group that has
			// none yet, so only that group can change.
			ProtoV6ProviderFactories: factories(t),
			ConfigFile:               config.StaticFile("testdata/rename_store.tf"),
			ConfigVariables: config.Variables{
				"iris_url":              config.StringVariable(server.URL + "/gateway"),
				"name":                  config.StringVariable("after"),
				"ownership_mode":        config.StringVariable("ENABLED"),
				"summarization_enabled": config.BoolVariable(false),
			},
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(store, plancheck.ResourceActionUpdate),
				plansUnknowns{
					address:  store,
					known:    slices.Concat(statusSettings, ownershipSettings, exclusionSettings, independentSettings),
					unknowns: []string{"summarization.trigger_strategy", "summarization.event_count"},
				},
			}},
		},
	}})
}
