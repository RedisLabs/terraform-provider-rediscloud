package iris

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// GET responses are authoritative; omitted service settings are cleared.
func (m *AgentMemoryModel) setFromAPI(ctx context.Context, current *agentMemoryResponse) diag.Diagnostics {
	failure := current.Failure
	if failure == nil {
		failure = &memoryFailure{}
	}
	m.CreatedAt = types.StringPointerValue(current.CreatedAt)
	m.ExtractionStrategy = types.StringPointerValue(current.ExtractionStrategy)
	m.FailureMessage = types.StringPointerValue(failure.Message)
	m.FailureOccurredAt = types.StringPointerValue(failure.OccurredAt)
	m.State = types.StringPointerValue(current.State)
	m.SubscriptionID = types.StringPointerValue(current.SubscriptionID)
	m.Name = types.StringPointerValue(current.Name)
	if current.StoreID != nil {
		m.ID = types.StringPointerValue(current.StoreID)
	}
	if current.Database != nil {
		m.DatabaseID = types.StringValue(current.Database.DatabaseID)
	}
	// Inline custom types are a create-only snapshot omitted from GET responses.
	if m.CustomMemoryTypes.IsNull() || m.CustomMemoryTypes.IsUnknown() {
		m.CustomMemoryTypes = types.SetValueMust(customMemoryTypeElementType, nil)
	}
	m.setMemorySettingsFromAPI(current)
	m.setSummarizationFromAPI(current.Summarization)
	m.setModelSelectionsFromAPI(current.LongTermMemory)
	diagnostics := m.setExclusionsFromAPI(ctx, current.LongTermMemoryExclusions)
	diagnostics.Append(m.setEndpointsFromAPI(ctx, current.Endpoints)...)
	return diagnostics
}

func (m *AgentMemoryModel) setMemorySettingsFromAPI(current *agentMemoryResponse) {
	short := current.ShortMemory
	if short == nil {
		short = &memoryTTL{}
	}
	long := current.LongTermMemory
	if long == nil {
		long = &longTermMemoryConfig{}
	}
	cadence := current.ExtractionCadence
	if cadence == nil {
		cadence = &memoryCadence{}
	}
	m.ShortMemoryTTLSeconds = types.Int64PointerValue(short.TTLSeconds)
	m.LongTermMemoryTTLSeconds = types.Int64PointerValue(long.TTLSeconds)
	m.SessionSummaryEnabled = types.BoolPointerValue(long.SessionSummaryEnabled)
	m.ExtractionIntervalSeconds = types.Int64PointerValue(cadence.ActiveIntervalSeconds)
	m.Ownership = ownershipFromAPI(current.Ownership)
}

func (m *AgentMemoryModel) setSummarizationFromAPI(summarization *memorySummarization) {
	m.Summarization = summarizationFromAPI(summarization)
}

func (m *AgentMemoryModel) setModelSelectionsFromAPI(long *longTermMemoryConfig) {
	if long == nil {
		long = &longTermMemoryConfig{}
	}
	llm := long.LLM
	if llm == nil {
		llm = &modelConfig{}
	}
	embedding := long.Embedding
	if embedding == nil {
		embedding = &modelConfig{}
	}
	classification := long.Classification
	if classification == nil {
		classification = &modelConfig{}
	}
	m.LLMProvider = types.StringPointerValue(llm.Provider)
	m.LLMModel = types.StringPointerValue(llm.Model)
	m.EmbeddingProvider = types.StringPointerValue(embedding.Provider)
	m.EmbeddingModel = types.StringPointerValue(embedding.Model)
	m.ClassificationProvider = types.StringPointerValue(classification.Provider)
	m.ClassificationModel = types.StringPointerValue(classification.Model)
}

func (m *AgentMemoryModel) setExclusionsFromAPI(ctx context.Context, exclusions *memoryExclusions) diag.Diagnostics {
	var diagnostics diag.Diagnostics
	m.Exclusions, diagnostics = exclusionsFromAPI(ctx, exclusions)
	return diagnostics
}

func (m *AgentMemoryModel) setEndpointsFromAPI(ctx context.Context, endpoints []memoryEndpoint) diag.Diagnostics {
	var diagnostics diag.Diagnostics
	models := make([]EndpointModel, 0, len(endpoints))
	for _, v := range endpoints {
		ips, d := types.SetValueFrom(ctx, types.StringType, v.EgressIPs)
		diagnostics.Append(d...)
		models = append(models, EndpointModel{URL: types.StringValue(v.URL), Provider: types.StringValue(v.Provider), Region: types.StringValue(v.Region), EgressIPs: ips, Accessible: types.BoolValue(v.Accessible)})
	}
	value, d := types.SetValueFrom(ctx, endpointElementType, models)
	diagnostics.Append(d...)
	m.Endpoints = value
	return diagnostics
}
