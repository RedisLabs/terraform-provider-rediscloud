package iris

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
)

var (
	_ resource.Resource                = (*agentMemoryResource)(nil)
	_ resource.ResourceWithConfigure   = (*agentMemoryResource)(nil)
	_ resource.ResourceWithImportState = (*agentMemoryResource)(nil)
)

type agentMemoryResource struct{ client *client.IrisServiceClient }

func NewAgentMemoryResource() resource.Resource { return &agentMemoryResource{} }

func (r *agentMemoryResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_iris_agent_memory"
}

func (r *agentMemoryResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = AgentMemoryResourceSchema(ctx)
}

func AgentMemoryResourceSchema(ctx context.Context) schema.Schema {
	return schema.Schema{
		Description: "An Iris Agent Memory store backed by an existing Redis Cloud database.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "Resource identifier used for import.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},

			"name": schema.StringAttribute{
				Required:    true,
				Description: "Name of the memory store.",
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"database_id": schema.StringAttribute{
				Required:      true,
				Description:   "Redis Cloud database ID. Changing the database replaces the store.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:    []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"created_at": schema.StringAttribute{
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				Computed:      true,
				Description:   "UTC creation timestamp.",
			},
			"state": schema.StringAttribute{
				Computed:      true,
				Description:   "Provisioning state; READY means the store is usable.",
				PlanModifiers: []planmodifier.String{keepWhileReady()},
			},
			"subscription_id": schema.StringAttribute{
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				Computed:      true,
				Description:   "Database subscription ID.",
			},
			"failure_message": schema.StringAttribute{
				Computed:      true,
				Description:   "Failure message when the store is unavailable.",
				PlanModifiers: []planmodifier.String{keepWhileReady()},
			},
			"failure_occurred_at": schema.StringAttribute{
				Computed:      true,
				Description:   "UTC timestamp of the provisioning failure.",
				PlanModifiers: []planmodifier.String{keepWhileReady()},
			},
			"ownership": schema.SingleNestedAttribute{
				Optional:      true,
				Computed:      true,
				Description:   "Ownership policy of the store. Only the mode is set; Iris reports the policy that follows from it.",
				PlanModifiers: []planmodifier.Object{keepNestedFollowing("mode", "enabled", "source")},
				Attributes: map[string]schema.Attribute{
					"mode": schema.StringAttribute{
						Optional:    true,
						Computed:    true,
						Description: "Ownership policy. INHERIT uses the tenant or global default.",
						Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
					},
					"enabled": schema.BoolAttribute{
						Computed:    true,
						Description: "Whether ownership checks are effective.",
					},
					"source": schema.StringAttribute{
						Computed:    true,
						Description: "Source of the effective ownership policy: STORE, TENANT or GLOBAL.",
					},
				},
			},
			"flush_on_delete": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Delete short-term sessions on destroy. Long-term memories are retained.",
				Default:     booldefault.StaticBool(false),
			},
			"extraction_strategy": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				Description:   "Memory extraction strategy. Changing it replaces the store.",
				Validators:    []validator.String{stringvalidator.LengthAtLeast(1)},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown(), stringplanmodifier.RequiresReplaceIfConfigured()},
			},
			"short_memory_ttl_seconds": schema.Int64Attribute{
				Optional:      true,
				Computed:      true,
				Description:   "Short-term memory TTL in seconds.",
				Validators:    []validator.Int64{int64validator.AtLeast(1)},
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"long_term_memory_ttl_seconds": schema.Int64Attribute{
				Optional:      true,
				Computed:      true,
				Description:   "Long-term memory TTL in seconds.",
				Validators:    []validator.Int64{int64validator.AtLeast(1)},
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"session_summary_enabled": schema.BoolAttribute{
				Optional:      true,
				Computed:      true,
				Description:   "Extract session summaries into long-term memory.",
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"extraction_interval_seconds": schema.Int64Attribute{
				Optional:      true,
				Computed:      true,
				Description:   "Interval between extraction runs in seconds.",
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
				Validators:    []validator.Int64{int64validator.AtLeast(1)},
			},
			"summarization": schema.SingleNestedAttribute{
				Optional:      true,
				Computed:      true,
				Description:   "Session summarization. Iris stores these settings together, so a setting that you leave out keeps its current value.",
				PlanModifiers: []planmodifier.Object{keepNested()},
				Attributes: map[string]schema.Attribute{
					"enabled": schema.BoolAttribute{
						Optional:    true,
						Computed:    true,
						Description: "Condense long sessions into a running summary.",
					},
					"trigger_strategy": schema.StringAttribute{
						Optional:    true,
						Computed:    true,
						Description: "Session summarization trigger. EVENT_COUNT is the only supported value, and Iris uses it when this is left out.",
						Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
					},
					"event_count": schema.SingleNestedAttribute{
						Optional:    true,
						Computed:    true,
						Description: "Event-count trigger of the summarization.",
						Attributes: map[string]schema.Attribute{
							"threshold": schema.Int64Attribute{
								Optional:    true,
								Computed:    true,
								Description: "Event count for session summarization. It must be greater than retain_count.",
								Validators:  []validator.Int64{int64validator.AtLeast(1)},
							},
							"retain_count": schema.Int64Attribute{
								Optional:    true,
								Computed:    true,
								Description: "Number of recent events to retain after summarization.",
								Validators:  []validator.Int64{int64validator.AtLeast(0)},
							},
						},
					},
				},
			},
			"exclusions": schema.SingleNestedAttribute{
				Optional:      true,
				Computed:      true,
				Description:   "Sensitive-data exclusions. Iris stores them together, so a part that you leave out keeps its current value.",
				PlanModifiers: []planmodifier.Object{keepNested()},
				Attributes: map[string]schema.Attribute{
					"enabled": schema.BoolAttribute{
						Optional:    true,
						Computed:    true,
						Description: "Enable sensitive-data exclusions.",
					},
					"semantic": schema.SingleNestedAttribute{
						Optional:    true,
						Computed:    true,
						Description: "Semantic sensitive-data exclusions.",
						Attributes: map[string]schema.Attribute{
							"enabled": schema.BoolAttribute{
								Optional:    true,
								Computed:    true,
								Description: "Enable semantic sensitive-data exclusions.",
							},
							"prompt": schema.StringAttribute{
								Optional:    true,
								Computed:    true,
								Description: "Instructions describing what semantic exclusion should remove.",
							},
						},
					},
					"built_in_detectors": schema.SingleNestedAttribute{
						Optional:    true,
						Computed:    true,
						Description: "The built-in detector group.",
						Attributes: map[string]schema.Attribute{
							"enabled": schema.BoolAttribute{
								Optional:    true,
								Computed:    true,
								Description: "Enable the built-in detector group.",
							},
							"detectors": builtInDetectorsAttribute(),
						},
					},
					"custom_detectors": schema.SingleNestedAttribute{
						Optional:    true,
						Computed:    true,
						Description: "The custom detector group.",
						Attributes: map[string]schema.Attribute{
							"enabled": schema.BoolAttribute{
								Optional:    true,
								Computed:    true,
								Description: "Enable the custom detector group.",
							},
							"detectors": customDetectorsAttribute(),
						},
					},
				},
			},
			"llm_provider": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				Description:   "LLM provider. Changing it replaces the store.",
				Validators:    []validator.String{stringvalidator.LengthAtLeast(1)},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown(), stringplanmodifier.RequiresReplaceIfConfigured()},
			},
			"llm_model": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				Description:   "LLM model.",
				Validators:    []validator.String{stringvalidator.LengthAtLeast(1)},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"llm_api_key": schema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				WriteOnly:   true,
				Description: "LLM API key. Write-only; omitted from plan and state. Increment llm_api_key_version to rotate. Omit the key and its version for providers that require no credentials.",
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"llm_api_key_version": schema.Int64Attribute{Optional: true, Description: "Positive credential rotation version. Increment whenever llm_api_key changes.", Validators: []validator.Int64{int64validator.AtLeast(1)}},
			"embedding_provider": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				Description:   "Embedding provider. Changing it replaces the store.",
				Validators:    []validator.String{stringvalidator.LengthAtLeast(1)},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown(), stringplanmodifier.RequiresReplaceIfConfigured()},
			},
			"embedding_model": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				Description:   "Embedding model. Changing it replaces the store.",
				Validators:    []validator.String{stringvalidator.LengthAtLeast(1)},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown(), stringplanmodifier.RequiresReplaceIfConfigured()},
			},
			"embedding_api_key": schema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				WriteOnly:   true,
				Description: "Embedding API key. Write-only; omitted from plan and state. Increment embedding_api_key_version to rotate. Omit the key and its version for providers that require no credentials.",
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"embedding_api_key_version": schema.Int64Attribute{Optional: true, Description: "Positive credential rotation version. Increment whenever embedding_api_key changes.", Validators: []validator.Int64{int64validator.AtLeast(1)}},
			"classification_provider": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				Description:   "Classification provider. Changing it replaces the store, so an existing store's provider must be known during planning.",
				Validators:    []validator.String{stringvalidator.LengthAtLeast(1)},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown(), stringplanmodifier.RequiresReplaceIf(classificationProviderChanged, "Changing the classification provider replaces the store.", "Changing the classification provider replaces the store.")},
			},
			"classification_model": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				Description:   "Classification model.",
				Validators:    []validator.String{stringvalidator.LengthAtLeast(1)},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"classification_api_key": schema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				WriteOnly:   true,
				Description: "Classification API key. Write-only; omitted from plan and state. Increment classification_api_key_version to rotate. Omit the key and its version for providers that require no credentials.",
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"classification_api_key_version": schema.Int64Attribute{Optional: true, Description: "Positive credential rotation version. Increment whenever classification_api_key changes.", Validators: []validator.Int64{int64validator.AtLeast(1)}},
			"endpoints":                      schema.SetAttribute{Computed: true, ElementType: endpointElementType, PlanModifiers: []planmodifier.Set{keepWhileReady()}, Description: "API endpoints for accessing the store. Each has a `url`, the cloud `provider` and `region` it runs in, its `egress_ips`, and `accessible`, whether it can reach the database given those egress IPs and the database CIDR allow-list."}}, Blocks: map[string]schema.Block{
			"timeouts":           timeouts.BlockAll(ctx),
			"custom_memory_type": customMemoryTypeBlock(),
		}}
}

func (r *agentMemoryResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configuredClient(req, "agent-memory", &resp.Diagnostics)
}

var _ resource.ResourceWithConfigValidators = (*agentMemoryResource)(nil)

func (*agentMemoryResource) ConfigValidators(context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{
		resourcevalidator.RequiredTogether(path.MatchRoot("llm_api_key"), path.MatchRoot("llm_api_key_version")),
		resourcevalidator.RequiredTogether(path.MatchRoot("embedding_api_key"), path.MatchRoot("embedding_api_key_version")),
		resourcevalidator.RequiredTogether(path.MatchRoot("classification_api_key"), path.MatchRoot("classification_api_key_version")),
	}
}

// Adding classification is supported; changing an existing provider is not. An unknown
// configured value never gets here for a store that has a provider, because ModifyPlan
// rejects it: neither keeping nor replacing the store can be planned safely for it.
func classificationProviderChanged(_ context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
	resp.RequiresReplace = !req.ConfigValue.IsNull() && !req.ConfigValue.IsUnknown() && !req.StateValue.IsNull() && !req.StateValue.Equal(req.PlanValue)
}

func (r *agentMemoryResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, err := importParts(req.ID, 1)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Iris import identifier", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("flush_on_delete"), false)...)
}
