package iris

import (
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type AgentMemoryModel struct {
	Timeouts                     timeouts.Value `tfsdk:"timeouts"`
	ID                           types.String   `tfsdk:"id"`
	Name                         types.String   `tfsdk:"name"`
	DatabaseID                   types.String   `tfsdk:"database_id"`
	CreatedAt                    types.String   `tfsdk:"created_at"`
	State                        types.String   `tfsdk:"state"`
	SubscriptionID               types.String   `tfsdk:"subscription_id"`
	FailureMessage               types.String   `tfsdk:"failure_message"`
	FailureOccurredAt            types.String   `tfsdk:"failure_occurred_at"`
	OwnershipSource              types.String   `tfsdk:"ownership_source"`
	OwnershipEnabled             types.Bool     `tfsdk:"ownership_enabled"`
	FlushOnDelete                types.Bool     `tfsdk:"flush_on_delete"`
	ExtractionStrategy           types.String   `tfsdk:"extraction_strategy"`
	ShortMemoryTTLSeconds        types.Int64    `tfsdk:"short_memory_ttl_seconds"`
	LongTermMemoryTTLSeconds     types.Int64    `tfsdk:"long_term_memory_ttl_seconds"`
	SessionSummaryEnabled        types.Bool     `tfsdk:"session_summary_enabled"`
	ExtractionIntervalSeconds    types.Int64    `tfsdk:"extraction_interval_seconds"`
	OwnershipMode                types.String   `tfsdk:"ownership_mode"`
	SummarizationEnabled         types.Bool     `tfsdk:"summarization_enabled"`
	SummarizationTriggerStrategy types.String   `tfsdk:"summarization_trigger_strategy"`
	SummarizationEventThreshold  types.Int64    `tfsdk:"summarization_event_threshold"`
	SummarizationRetainCount     types.Int64    `tfsdk:"summarization_retain_count"`
	ExclusionsEnabled            types.Bool     `tfsdk:"exclusions_enabled"`
	SemanticExclusionsEnabled    types.Bool     `tfsdk:"semantic_exclusions_enabled"`
	BuiltInDetectorsEnabled      types.Bool     `tfsdk:"built_in_detectors_enabled"`
	CustomDetectorsEnabled       types.Bool     `tfsdk:"custom_detectors_enabled"`
	SemanticExclusionsPrompt     types.String   `tfsdk:"semantic_exclusions_prompt"`
	LLMProvider                  types.String   `tfsdk:"llm_provider"`
	LLMModel                     types.String   `tfsdk:"llm_model"`
	LLMAPIKey                    types.String   `tfsdk:"llm_api_key"`
	LLMAPIKeyVersion             types.Int64    `tfsdk:"llm_api_key_version"`
	EmbeddingProvider            types.String   `tfsdk:"embedding_provider"`
	EmbeddingModel               types.String   `tfsdk:"embedding_model"`
	EmbeddingAPIKey              types.String   `tfsdk:"embedding_api_key"`
	EmbeddingAPIKeyVersion       types.Int64    `tfsdk:"embedding_api_key_version"`
	ClassificationProvider       types.String   `tfsdk:"classification_provider"`
	ClassificationModel          types.String   `tfsdk:"classification_model"`
	ClassificationAPIKey         types.String   `tfsdk:"classification_api_key"`
	ClassificationAPIKeyVersion  types.Int64    `tfsdk:"classification_api_key_version"`
	Endpoints                    types.Set      `tfsdk:"endpoints"`
	CustomMemoryTypes            types.Set      `tfsdk:"custom_memory_type"`
	BuiltInDetectors             types.Set      `tfsdk:"built_in_detector"`
	CustomDetectors              types.Set      `tfsdk:"custom_detector"`
}
