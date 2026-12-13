package unit_test

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/require"
)

func TestIrisStoreCreationRejectsImplicitlyDisabledGroups(t *testing.T) {
	f, server := newFixture(t)
	resource.UnitTest(t, resource.TestCase{Steps: []resource.TestStep{
		{ProtoV6ProviderFactories: factories(t), ConfigFile: config.StaticFile("testdata/partial_store.tf"), ConfigVariables: config.Variables{"iris_url": config.StringVariable(server.URL + "/gateway"), "partial": config.BoolVariable(true)}, PlanOnly: true, ExpectError: regexp.MustCompile("Missing store setting")},
	}})
	f.mu.Lock()
	defer f.mu.Unlock()
	require.Zero(t, f.creates)
}

func TestIrisStoreReplacementRequiresCreationSettings(t *testing.T) {
	f, server := newFixture(t)
	resource.UnitTest(t, resource.TestCase{Steps: []resource.TestStep{
		{ProtoV6ProviderFactories: factories(t), ConfigFile: config.StaticFile("testdata/partial_store.tf"), ConfigVariables: config.Variables{"iris_url": config.StringVariable(server.URL + "/gateway")}},
		{ProtoV6ProviderFactories: factories(t), ConfigFile: config.StaticFile("testdata/partial_store.tf"), ConfigVariables: config.Variables{"iris_url": config.StringVariable(server.URL + "/gateway"), "partial": config.BoolVariable(true), "database_id": config.StringVariable("db-2")}, PlanOnly: true, ExpectError: regexp.MustCompile("Missing store setting")},
	}})
	f.mu.Lock()
	defer f.mu.Unlock()
	require.Equal(t, 1, f.creates)
	require.Equal(t, 1, f.deletes, "only final test cleanup may destroy the original store")
}

func TestIrisStorePartialSettingsPreserveOmittedValues(t *testing.T) {
	for _, tc := range []struct {
		edit, attribute, value string
	}{
		{"summary_threshold", "summarization.event_count.threshold", "200"},
		{"summary_retain", "summarization.event_count.retain_count", "0"},
		{"summary_trigger", "summarization.trigger_strategy", "EVENT_COUNT"},
		{"semantic_enabled", "exclusions.semantic.enabled", "false"},
		{"semantic_prompt", "exclusions.semantic.prompt", "new prompt"},
		{"built_in_enabled", "exclusions.built_in_detectors.enabled", "false"},
		{"custom_enabled", "exclusions.custom_detectors.enabled", "false"},
		{"detector_action", "exclusions.built_in_detectors.detectors.*.action", "REDACT"},
	} {
		t.Run(tc.edit, func(t *testing.T) {
			f, server := newFixture(t)
			const address = "rediscloud_iris_agent_memory.store"
			expected := map[string]string{
				"exclusions.enabled": "true", "summarization.enabled": "true", "summarization.trigger_strategy": "EVENT_COUNT",
				"summarization.event_count.threshold": "100", "summarization.event_count.retain_count": "10",
				"exclusions.semantic.enabled": "true", "exclusions.semantic.prompt": "private data",
				"exclusions.built_in_detectors.enabled": "true", "exclusions.custom_detectors.enabled": "true",
			}
			var checks []resource.TestCheckFunc
			if tc.edit == "detector_action" {
				checks = append(checks, resource.TestCheckTypeSetElemNestedAttrs(address, "exclusions.built_in_detectors.detectors.*", map[string]string{"id": "email", "action": tc.value}))
			} else {
				expected[tc.attribute] = tc.value
			}
			for name, value := range expected {
				checks = append(checks, resource.TestCheckResourceAttr(address, name, value))
			}
			resource.UnitTest(t, resource.TestCase{Steps: []resource.TestStep{
				{ProtoV6ProviderFactories: factories(t), ConfigFile: config.StaticFile("testdata/partial_store.tf"), ConfigVariables: config.Variables{"iris_url": config.StringVariable(server.URL + "/gateway")}},
				{ProtoV6ProviderFactories: factories(t), ConfigFile: config.StaticFile("testdata/partial_store.tf"), ConfigVariables: config.Variables{"iris_url": config.StringVariable(server.URL + "/gateway"), "partial": config.BoolVariable(true), "edit": config.StringVariable(tc.edit)}, Check: resource.ComposeTestCheckFunc(checks...)},
				{ProtoV6ProviderFactories: factories(t), ConfigFile: config.StaticFile("testdata/partial_store.tf"), ConfigVariables: config.Variables{"iris_url": config.StringVariable(server.URL + "/gateway"), "partial": config.BoolVariable(true), "edit": config.StringVariable(tc.edit)}, PlanOnly: true},
			}})
			f.mu.Lock()
			defer f.mu.Unlock()
			require.Equal(t, 1, f.creates)
			require.Equal(t, 1, f.deletes)
			updates := 1
			if tc.edit == "summary_trigger" {
				updates = 0 // Taking control of the unchanged trigger needs no API write.
			}
			require.Equal(t, updates, f.updates)
		})
	}
}
