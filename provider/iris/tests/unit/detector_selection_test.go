package unit_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/stretchr/testify/require"
)

// Leaving the detectors out keeps the selection the store has, as Iris does, and an empty list clears it.
func TestIrisDetectorsAreKeptWhenLeftOutAndClearedWhenEmpty(t *testing.T) {
	f, server := newFixture(t)
	const store = "rediscloud_iris_agent_memory.store"
	const count = "exclusions.built_in_detectors.detectors.#"
	resource.UnitTest(t, resource.TestCase{Steps: []resource.TestStep{
		{
			ProtoV6ProviderFactories: factories(t),
			ConfigFile:               config.StaticFile("testdata/detector_selection.tf"),
			ConfigVariables: config.Variables{
				"iris_url":  config.StringVariable(server.URL + "/gateway"),
				"selection": config.StringVariable("select"),
			},
			Check: resource.TestCheckResourceAttr(store, count, "1"),
		},
		{
			// Nothing changes, so there is nothing to plan.
			ProtoV6ProviderFactories: factories(t),
			ConfigFile:               config.StaticFile("testdata/detector_selection.tf"),
			ConfigVariables: config.Variables{
				"iris_url":  config.StringVariable(server.URL + "/gateway"),
				"selection": config.StringVariable("omit"),
			},
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
			Check:            resource.TestCheckResourceAttr(store, count, "1"),
		},
		{
			ProtoV6ProviderFactories: factories(t),
			ConfigFile:               config.StaticFile("testdata/detector_selection.tf"),
			ConfigVariables: config.Variables{
				"iris_url":  config.StringVariable(server.URL + "/gateway"),
				"selection": config.StringVariable("clear"),
			},
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(store, plancheck.ResourceActionUpdate)}},
			Check:            resource.TestCheckResourceAttr(store, count, "0"),
		},
		{
			ProtoV6ProviderFactories: factories(t),
			ConfigFile:               config.StaticFile("testdata/detector_selection.tf"),
			ConfigVariables: config.Variables{
				"iris_url":  config.StringVariable(server.URL + "/gateway"),
				"selection": config.StringVariable("omit"),
			},
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
			Check:            resource.TestCheckResourceAttr(store, count, "0"),
		},
	}})
	f.mu.Lock()
	defer f.mu.Unlock()
	require.Equal(t, 1, f.creates)
	require.Equal(t, 1, f.updates, "only clearing the selection writes to Iris")
}
