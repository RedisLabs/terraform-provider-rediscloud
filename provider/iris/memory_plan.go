package iris

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

var _ resource.ResourceWithModifyPlan = (*agentMemoryResource)(nil)

func (*agentMemoryResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var config, previous AgentMemoryModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if !req.State.Raw.IsNull() {
		resp.Diagnostics.Append(req.State.Get(ctx, &previous)...)
	}
	if resp.Diagnostics.HasError() {
		return
	}
	config.validateGroups(previous, &resp.Diagnostics)
	config.validateModelSelections(previous, &resp.Diagnostics)
}

func (m AgentMemoryModel) validateModelSelections(previous AgentMemoryModel, diagnostics *diag.Diagnostics) {
	// Selecting either model requires both selections. Credentials depend on the
	// selected provider and are validated by Iris, including keyless providers.
	selected := optionalString(m.LLMProvider) != nil || optionalString(m.LLMModel) != nil || optionalString(m.LLMAPIKey) != nil ||
		optionalString(m.EmbeddingProvider) != nil || optionalString(m.EmbeddingModel) != nil || optionalString(m.EmbeddingAPIKey) != nil
	requireStoreSetting("llm_provider", m.LLMProvider, previous.LLMProvider, selected, diagnostics)
	requireStoreSetting("llm_model", m.LLMModel, previous.LLMModel, selected, diagnostics)
	requireStoreSetting("embedding_provider", m.EmbeddingProvider, previous.EmbeddingProvider, selected, diagnostics)
	requireStoreSetting("embedding_model", m.EmbeddingModel, previous.EmbeddingModel, selected, diagnostics)
	classification := optionalString(m.ClassificationProvider) != nil || optionalString(m.ClassificationModel) != nil || optionalString(m.ClassificationAPIKey) != nil
	requireStoreSetting("classification_provider", m.ClassificationProvider, previous.ClassificationProvider, classification, diagnostics)
	// Changing an existing classification provider replaces the store, and an unknown value
	// cannot be told apart from a change until apply. Planning an update and then resolving
	// to another provider makes Terraform reject the final plan, while planning a replacement
	// could destroy a store whose provider turns out to be unchanged. Reject the plan before
	// either can happen. Adding classification to a store that has none is an update either way.
	if m.ClassificationProvider.IsUnknown() && !previous.ClassificationProvider.IsNull() {
		diagnostics.AddAttributeError(path.Root("classification_provider"), "Unknown classification provider",
			"This store already has a classification provider, and changing it replaces the store. Its configured value is not known until apply, so Terraform cannot plan whether the store is kept or replaced. Use a value that is known during planning, such as a literal or an input variable.")
	}
	requireStoreSetting("classification_model", m.ClassificationModel, previous.ClassificationModel, classification, diagnostics)
}

func (m AgentMemoryModel) validateGroups(previous AgentMemoryModel, diagnostics *diag.Diagnostics) {
	summary, earlier := summarizationValuesOf(m.Summarization), summarizationValuesOf(previous.Summarization)
	counts := optionalInt64(summary.Threshold) != nil || optionalInt64(summary.RetainCount) != nil
	summarization := path.Root("summarization")
	requireStoreSettingAt(summarization.AtName("enabled"), summary.Enabled, earlier.Enabled, counts || optionalString(summary.TriggerStrategy) != nil, diagnostics)
	enabled := summary.Enabled.ValueBool() || (summary.Enabled.IsNull() && earlier.Enabled.ValueBool())
	requireStoreSettingAt(summarization.AtName("event_count").AtName("threshold"), summary.Threshold, earlier.Threshold, enabled, diagnostics)
	semantic := optionalBool(m.SemanticExclusionsEnabled) != nil || optionalString(m.SemanticExclusionsPrompt) != nil
	builtIn := optionalBool(m.BuiltInDetectorsEnabled) != nil || len(m.BuiltInDetectors.Elements()) > 0
	custom := optionalBool(m.CustomDetectorsEnabled) != nil || len(m.CustomDetectors.Elements()) > 0
	requireStoreSetting("exclusions_enabled", m.ExclusionsEnabled, previous.ExclusionsEnabled, semantic || builtIn || custom, diagnostics)
	requireStoreSetting("semantic_exclusions_enabled", m.SemanticExclusionsEnabled, previous.SemanticExclusionsEnabled, optionalString(m.SemanticExclusionsPrompt) != nil, diagnostics)
	requireStoreSetting("built_in_detectors_enabled", m.BuiltInDetectorsEnabled, previous.BuiltInDetectorsEnabled, len(m.BuiltInDetectors.Elements()) > 0, diagnostics)
	requireStoreSetting("custom_detectors_enabled", m.CustomDetectorsEnabled, previous.CustomDetectorsEnabled, len(m.CustomDetectors.Elements()) > 0, diagnostics)
}

// Omitted settings can be inherited on update. Unknown configured values defer
// validation; missing creation settings must not silently disable a group.
func requireStoreSetting(name string, configured, previous attr.Value, needed bool, diagnostics *diag.Diagnostics) {
	requireStoreSettingAt(path.Root(name), configured, previous, needed, diagnostics)
}

// requireStoreSettingAt is requireStoreSetting for a setting inside a nested attribute.
func requireStoreSettingAt(setting path.Path, configured, previous attr.Value, needed bool, diagnostics *diag.Diagnostics) {
	if needed && configured.IsNull() && previous.IsNull() {
		diagnostics.AddAttributeError(setting, "Missing store setting", fmt.Sprintf("Configure %s explicitly when supplying its related settings. Existing stores may omit it when its value is already known in state.", setting))
	}
}
