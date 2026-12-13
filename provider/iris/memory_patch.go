package iris

import (
	"cmp"
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// apiPatch compares Terraform's plan with state; create uses empty prior state. Omitted or unknown scalar values
// leave the service setting alone; repeated detector blocks are authoritative.
// Write-only model keys come from configuration and require a version change.
func (m *AgentMemoryModel) apiPatch(ctx context.Context, config, previous AgentMemoryModel) (agentMemorySettings, diag.Diagnostics) {
	result := agentMemorySettings{Name: changedString(m.Name, previous.Name)}
	if ttl := changedInt64(m.ShortMemoryTTLSeconds, previous.ShortMemoryTTLSeconds); ttl != nil {
		result.ShortMemory = &memoryTTL{TTLSeconds: ttl}
	}
	if interval := changedInt64(m.ExtractionIntervalSeconds, previous.ExtractionIntervalSeconds); interval != nil {
		result.ExtractionCadence = &memoryCadence{ActiveIntervalSeconds: interval}
	}
	if mode := changedString(ownershipModeOf(m.Ownership), ownershipModeOf(previous.Ownership)); mode != nil {
		result.Ownership = &memoryOwnership{Mode: mode}
	}
	result.LongTermMemory = m.longTermMemoryPatch(config, previous)
	result.Summarization = m.summarizationPatch(previous)
	exclusions, diagnostics := m.exclusionsPatch(ctx, previous)
	result.LongTermMemoryExclusions = exclusions
	return result, diagnostics
}

func (m *AgentMemoryModel) longTermMemoryPatch(config, previous AgentMemoryModel) *longTermMemoryConfig {
	result := longTermMemoryConfig{
		TTLSeconds:            changedInt64(m.LongTermMemoryTTLSeconds, previous.LongTermMemoryTTLSeconds),
		SessionSummaryEnabled: changedBool(m.SessionSummaryEnabled, previous.SessionSummaryEnabled),
		LLM:                   modelPatch(m.LLMProvider, m.LLMModel, config.LLMAPIKey, previous.LLMProvider, previous.LLMModel, changedInt64(m.LLMAPIKeyVersion, previous.LLMAPIKeyVersion) != nil),
		Embedding:             modelPatch(m.EmbeddingProvider, m.EmbeddingModel, config.EmbeddingAPIKey, previous.EmbeddingProvider, previous.EmbeddingModel, changedInt64(m.EmbeddingAPIKeyVersion, previous.EmbeddingAPIKeyVersion) != nil),
		Classification:        modelPatch(m.ClassificationProvider, m.ClassificationModel, config.ClassificationAPIKey, previous.ClassificationProvider, previous.ClassificationModel, changedInt64(m.ClassificationAPIKeyVersion, previous.ClassificationAPIKeyVersion) != nil),
	}
	if result == (longTermMemoryConfig{}) {
		return nil
	}
	return &result
}

func modelPatch(provider, model, key, previousProvider, previousModel types.String, rotate bool) *modelConfig {
	if changedString(provider, previousProvider) == nil && changedString(model, previousModel) == nil && !rotate {
		return nil
	}
	result := &modelConfig{
		Provider: cmp.Or(optionalString(provider), optionalString(previousProvider)),
		Model:    cmp.Or(optionalString(model), optionalString(previousModel)),
	}
	if rotate && optionalString(key) != nil {
		result.Credentials = &modelCredentials{Type: "API_KEY", APIKey: key.ValueString()}
	}
	return result
}

func (m *AgentMemoryModel) summarizationPatch(previous AgentMemoryModel) *memorySummarization {
	next, prior := summarizationValuesOf(m.Summarization), summarizationValuesOf(previous.Summarization)
	if changedBool(next.Enabled, prior.Enabled) == nil &&
		changedString(next.TriggerStrategy, prior.TriggerStrategy) == nil &&
		changedInt64(next.Threshold, prior.Threshold) == nil &&
		changedInt64(next.RetainCount, prior.RetainCount) == nil {
		return nil
	}
	// Iris replaces this group. Preserve unconfigured settings, including both
	// counts when changing just one of them.
	result := &memorySummarization{
		Enabled:         cmp.Or(optionalBool(next.Enabled), optionalBool(prior.Enabled)),
		TriggerStrategy: cmp.Or(optionalString(next.TriggerStrategy), optionalString(prior.TriggerStrategy)),
	}
	counts := memoryEventCount{
		Threshold:   cmp.Or(optionalInt64(next.Threshold), optionalInt64(prior.Threshold)),
		RetainCount: cmp.Or(optionalInt64(next.RetainCount), optionalInt64(prior.RetainCount)),
	}
	if counts != (memoryEventCount{}) {
		result.EventCount = &counts
	}
	return result
}

func (m *AgentMemoryModel) exclusionsPatch(ctx context.Context, previous AgentMemoryModel) (*memoryExclusions, diag.Diagnostics) {
	var diagnostics diag.Diagnostics
	next, prior := exclusionsValuesOf(m.Exclusions), exclusionsValuesOf(previous.Exclusions)
	result := memoryExclusions{Enabled: changedBool(next.Enabled, prior.Enabled)}
	if changedBool(next.SemanticEnabled, prior.SemanticEnabled) != nil || changedString(next.SemanticPrompt, prior.SemanticPrompt) != nil {
		result.Semantic = &memorySemanticExclusions{
			Enabled: cmp.Or(optionalBool(next.SemanticEnabled), optionalBool(prior.SemanticEnabled)),
			Prompt:  cmp.Or(optionalString(next.SemanticPrompt), optionalString(prior.SemanticPrompt)),
		}
	}
	if changedBool(next.BuiltInEnabled, prior.BuiltInEnabled) != nil || detectorSelectionsChanged(next.BuiltIn, prior.BuiltIn) {
		detectors, d := builtInDetectorsToAPI(ctx, selectedDetectors(next.BuiltIn, prior.BuiltIn))
		diagnostics.Append(d...)
		result.BuiltInDetectors = &memoryBuiltInDetectors{
			Enabled:   cmp.Or(optionalBool(next.BuiltInEnabled), optionalBool(prior.BuiltInEnabled)),
			Detectors: detectors,
		}
	}
	if changedBool(next.CustomEnabled, prior.CustomEnabled) != nil || detectorSelectionsChanged(next.Custom, prior.Custom) {
		detectors, d := customDetectorsToAPI(ctx, selectedDetectors(next.Custom, prior.Custom))
		diagnostics.Append(d...)
		result.CustomDetectors = &memoryCustomDetectors{
			Enabled:   cmp.Or(optionalBool(next.CustomEnabled), optionalBool(prior.CustomEnabled)),
			Detectors: detectors,
		}
	}
	if result == (memoryExclusions{}) {
		return nil, diagnostics
	}
	// Nested groups carry their required enabled flag. Omission would disable
	// exclusions on Iris even when only a detector or semantic prompt changed.
	result.Enabled = cmp.Or(optionalBool(next.Enabled), optionalBool(prior.Enabled))
	return &result, diagnostics
}

// detectorSelectionsChanged reports whether the configuration replaces the detectors a store has. Detectors
// that are left out keep what the store has, and a list that is configured, empty included, replaces it.
func detectorSelectionsChanged(next, previous types.Set) bool {
	if next.IsNull() || next.IsUnknown() {
		return false
	}
	return !next.Equal(previous) && (len(next.Elements()) > 0 || len(previous.Elements()) > 0)
}

// selectedDetectors are the detectors to send with a group: the configured ones, or else what the store has,
// since Iris reads an empty list as clearing the selection.
func selectedDetectors(next, previous types.Set) types.Set {
	if next.IsNull() || next.IsUnknown() {
		return previous
	}
	return next
}

func builtInDetectorsToAPI(ctx context.Context, value types.Set) ([]memoryBuiltInDetector, diag.Diagnostics) {
	result := make([]memoryBuiltInDetector, 0)
	if value.IsNull() || value.IsUnknown() {
		return result, nil
	}
	var models []BuiltInDetectorModel
	d := value.ElementsAs(ctx, &models, false)
	for _, m := range models {
		result = append(result, memoryBuiltInDetector{ID: m.ID.ValueString(), Enabled: m.Enabled.ValueBool(), Action: optionalString(m.Action)})
	}
	return result, d
}

func customDetectorsToAPI(ctx context.Context, value types.Set) ([]memoryCustomDetector, diag.Diagnostics) {
	result := make([]memoryCustomDetector, 0)
	if value.IsNull() || value.IsUnknown() {
		return result, nil
	}
	var models []CustomDetectorModel
	d := value.ElementsAs(ctx, &models, false)
	for _, m := range models {
		result = append(result, memoryCustomDetector{Name: m.Name.ValueString(), Enabled: m.Enabled.ValueBool(), Action: optionalString(m.Action), Matcher: memoryMatcher{Kind: "REGEX", Regex: memoryRegex{Pattern: m.Pattern.ValueString()}}})
	}
	return result, d
}
