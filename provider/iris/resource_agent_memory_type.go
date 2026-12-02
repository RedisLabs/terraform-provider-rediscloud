package iris

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
)

type agentMemoryTypeResource struct{ client *client.IrisServiceClient }

var (
	_ resource.Resource                = (*agentMemoryTypeResource)(nil)
	_ resource.ResourceWithConfigure   = (*agentMemoryTypeResource)(nil)
	_ resource.ResourceWithImportState = (*agentMemoryTypeResource)(nil)
)

func NewAgentMemoryTypeResource() resource.Resource { return &agentMemoryTypeResource{} }

func (r *agentMemoryTypeResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_iris_agent_memory_type"
}

func (r *agentMemoryTypeResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = AgentMemoryTypeResourceSchema(ctx)
}

func AgentMemoryTypeResourceSchema(ctx context.Context) schema.Schema {
	return schema.Schema{
		Description: "Manages a custom memory type. Description and fields are immutable within a store. Destroy disables extraction before unregistering the type, permanently retiring its name in that store. Use a new name for a different schema. Extraction can be updated only if a strategy was configured when the type was created.",
		Attributes: map[string]schema.Attribute{
			"description": schema.StringAttribute{
				Required:            true,
				Description:         "Human-readable description of what this memory type captures.",
				MarkdownDescription: "Human-readable description of what this memory type captures.",

				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"extraction_prompt":  schema.StringAttribute{Optional: true, Computed: true, Description: "Prompt for extracting memories of this type."},
			"extraction_enabled": schema.BoolAttribute{Optional: true, Computed: true, Description: "Whether extraction is active. Defaults to true when a prompt is supplied."},
			"id": schema.StringAttribute{
				Computed:            true,
				Description:         "Memory-type identifier in the form `<store_id>/<name>`, also used for import.",
				MarkdownDescription: "Memory-type identifier in the form `<store_id>/<name>`, also used for import.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:            true,
				Description:         "Unique type name within the store. Must not collide with built-in types\n(semantic, episodic, message, session_summary, session_summary_view).",
				MarkdownDescription: "Unique type name within the store. Must not collide with built-in types\n(semantic, episodic, message, session_summary, session_summary_view).",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{pathComponentValidator{}},
			},
			"revision": schema.StringAttribute{
				Computed:            true,
				Description:         "Opaque revision returned on reads. Server assigned; ignored on creation.",
				MarkdownDescription: "Opaque revision returned on reads. Server assigned; ignored on creation.",
			},
			"store_id": schema.StringAttribute{
				Required:            true,
				Description:         "Identifier of the parent memory store.",
				MarkdownDescription: "Identifier of the parent memory store.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{pathComponentValidator{}},
			},
		}, Blocks: map[string]schema.Block{"field": memoryFieldBlock(), "timeouts": timeouts.BlockAll(ctx)},
	}
}

func (r *agentMemoryTypeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configuredClient(req, "agent-memory", &resp.Diagnostics)
}

var _ resource.ResourceWithModifyPlan = (*agentMemoryTypeResource)(nil)

func (r *agentMemoryTypeResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	if req.State.Raw.IsNull() {
		var config AgentMemoryTypeModel
		resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
		if !resp.Diagnostics.HasError() && !config.ExtractionEnabled.IsNull() && !config.ExtractionEnabled.IsUnknown() && config.ExtractionPrompt.IsNull() {
			resp.Diagnostics.AddAttributeError(path.Root("extraction_prompt"), "Missing extraction prompt", "Configure extraction_prompt when creating a type with extraction_enabled. Existing strategies support enable-only updates.")
		}
		return
	}
	var previous, planned AgentMemoryTypeModel
	resp.Diagnostics.Append(req.State.Get(ctx, &previous)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &planned)...)
	if resp.Diagnostics.HasError() || planned.Name.IsUnknown() || planned.StoreID.IsUnknown() {
		return
	}
	// A new store is a new registry. A genuinely new name can also be created.
	if !planned.StoreID.Equal(previous.StoreID) || !strings.EqualFold(planned.Name.ValueString(), previous.Name.ValueString()) {
		return
	}
	detail := "Iris permanently retires removed memory-type names within a store. Deleting and recreating this name would fail. Use a distinct, unused type name or a different store."
	if previous.ExtractionPrompt.IsNull() && ((!planned.ExtractionPrompt.IsNull() && !planned.ExtractionPrompt.IsUnknown()) || (!planned.ExtractionEnabled.IsNull() && !planned.ExtractionEnabled.IsUnknown())) {
		resp.Diagnostics.AddAttributeError(path.Root("extraction_prompt"), "Missing extraction strategy", "Iris cannot add extraction to an existing type that was created without a strategy. Create a type with a distinct, unused name and configure extraction at creation.")
	}
	if !planned.Name.Equal(previous.Name) {
		resp.Diagnostics.AddAttributeError(path.Root("name"), "Immutable memory type", detail)
	}
	if !planned.Description.IsUnknown() && !planned.Description.Equal(previous.Description) {
		resp.Diagnostics.AddAttributeError(path.Root("description"), "Immutable memory type", detail)
	}
	fields, err := planned.Fields.ToTerraformValue(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Invalid memory fields", err.Error())
		return
	}
	if fields.IsFullyKnown() && !planned.Fields.Equal(previous.Fields) {
		resp.Diagnostics.AddAttributeError(path.Root("field"), "Immutable memory type", detail)
	}
}

func (r *agentMemoryTypeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, err := importParts(req.ID, 2)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Iris import identifier", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("store_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), parts[1])...)
}
