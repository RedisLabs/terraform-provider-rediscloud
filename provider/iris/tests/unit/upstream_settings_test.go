package unit_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/stretchr/testify/require"
)

// A setting that comes from another resource's output is not known during planning when that resource
// changes. The plan must leave it, and what Iris derives from it, to the apply, which then sends the
// update. A plan that kept the stored value instead would send nothing, and the output would never reach
// the store.
func TestIrisSettingsFromAnotherResourceAreAppliedWhenTheyChange(t *testing.T) {
	f, server := newFixture(t)
	const store = "rediscloud_iris_agent_memory.store"
	variables := func(threshold int, mode string, detectors ...string) config.Variables {
		ids := make([]config.Variable, 0, len(detectors))
		for _, id := range detectors {
			ids = append(ids, config.StringVariable(id))
		}
		return config.Variables{
			"iris_url":  config.StringVariable(server.URL + "/gateway"),
			"threshold": config.IntegerVariable(threshold),
			"mode":      config.StringVariable(mode),
			"detectors": config.ListVariable(ids...),
		}
	}
	resource.UnitTest(t, resource.TestCase{Steps: []resource.TestStep{
		{
			ProtoV6ProviderFactories: factories(t),
			ConfigFile:               config.StaticFile("testdata/upstream_settings.tf"),
			ConfigVariables:          variables(100, "INHERIT", "email"),
			Check:                    resource.TestCheckResourceAttr(store, "summarization.event_count.threshold", "100"),
		},
		{
			ProtoV6ProviderFactories: factories(t),
			ConfigFile:               config.StaticFile("testdata/upstream_settings.tf"),
			ConfigVariables:          variables(200, "ENABLED", "email", "us-ssn"),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(store, plancheck.ResourceActionUpdate),
				plansUnknowns{
					address: store,
					known: []string{
						"state", "failure_message", "failure_occurred_at", "endpoints",
						"summarization.enabled", "summarization.trigger_strategy", "summarization.event_count.retain_count",
						"exclusions.enabled", "exclusions.built_in_detectors.enabled", "exclusions.semantic", "exclusions.custom_detectors",
					},
					// Each of these comes from the output, or follows from the mode that does.
					unknowns: []string{
						"summarization.event_count.threshold", "ownership.mode", "ownership.enabled", "ownership.source",
						"exclusions.built_in_detectors.detectors",
					},
				},
			}},
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(store, "summarization.event_count.threshold", "200"),
				resource.TestCheckResourceAttr(store, "ownership.mode", "ENABLED"),
				resource.TestCheckResourceAttr(store, "exclusions.built_in_detectors.detectors.#", "2"),
			),
		},
		{
			// What the apply sent is what the store now has.
			ProtoV6ProviderFactories: factories(t),
			ConfigFile:               config.StaticFile("testdata/upstream_settings.tf"),
			ConfigVariables:          variables(200, "ENABLED", "email", "us-ssn"),
			PlanOnly:                 true,
		},
	}})
	f.mu.Lock()
	defer f.mu.Unlock()
	require.Equal(t, 1, f.creates)
	require.Equal(t, 1, f.updates, "the change of the upstream settings is one store update")
}
