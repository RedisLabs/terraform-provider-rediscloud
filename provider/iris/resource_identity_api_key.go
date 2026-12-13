package iris

import (
	"context"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
)

type identityAPIKeyResource struct{ client *client.IrisServiceClient }

var (
	_ resource.Resource              = (*identityAPIKeyResource)(nil)
	_ resource.ResourceWithConfigure = (*identityAPIKeyResource)(nil)
)

func NewIdentityAPIKeyResource() resource.Resource { return &identityAPIKeyResource{} }

func (r *identityAPIKeyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_iris_identity_api_key"
}

func (r *identityAPIKeyResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = IdentityAPIKeyResourceSchema(ctx)
}

const tenantDescription = "Tenant that owns the key and all of its grants; Iris allows one tenant per key and requires every store in a grant to belong to it. Omit it to use the service default at creation. Changing it replaces the key, as does a value that is only known at apply time, because Iris cannot move a key between tenants. Case is preserved; surrounding whitespace is not allowed."

func IdentityAPIKeyResourceSchema(ctx context.Context) schema.Schema {
	return schema.Schema{
		Description: "Manages an API key and its permission grants through the direct Iris Identity Service API. The generated token is returned only at creation and retained in Terraform state through refresh and updates. To replace a token, create another key resource, update consumers, then delete the old resource. Import is not supported because existing tokens cannot be recovered. Removing the key from Terraform state without destroying it, for example with `terraform state rm`, leaves it active in Iris. Grant and action order does not matter. Constraint configuration is not supported. Keys with service-managed constraints can be refreshed, renamed and deleted with a warning. Grant-policy updates are blocked while constraints are present so Terraform cannot discard those restrictions.",
		Blocks: map[string]schema.Block{
			"timeouts": timeouts.BlockAll(ctx),
			"grant": schema.SetNestedBlock{
				Description: "Permissions granted to the key. At least one grant is required; constraints are not supported.",
				NestedObject: schema.NestedBlockObject{Attributes: map[string]schema.Attribute{
					"product":       schema.StringAttribute{Required: true, Description: "Lowercase Iris product without surrounding whitespace, for example memory.", Validators: []validator.String{stringvalidator.LengthAtLeast(1), canonicalGrantNameValidator{}}},
					"resource_type": schema.StringAttribute{Required: true, Description: "Lowercase product resource type without surrounding whitespace. Use mem-store for Agent Memory.", Validators: []validator.String{stringvalidator.LengthAtLeast(1), canonicalGrantNameValidator{}}},
					"resource_id":   schema.StringAttribute{Required: true, Description: "The exact resource identifier.", Validators: []validator.String{stringvalidator.LengthAtLeast(1)}},
					"actions":       schema.SetAttribute{Required: true, ElementType: types.StringType, Description: "Allowed actions for this resource.", Validators: []validator.Set{setvalidator.SizeAtLeast(1), setvalidator.ValueStringsAre(stringvalidator.LengthAtLeast(1))}},
				}},
			},
		},
		Attributes: map[string]schema.Attribute{
			"created_at": schema.Int64Attribute{
				Description:   "Unix timestamp, in seconds, at which Iris created the key.",
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
				Computed:      true,
			},
			"expires_at": schema.Int64Attribute{
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(0),
				Description: "Future Unix timestamp at which Iris deletes the key; 0 or omitted means never. After expiry, configure a new future timestamp or 0 before recreating the key; Iris rejects a past timestamp at creation, and changing the expiry of an existing key to a past timestamp is rejected during planning. Fixed past timestamps are never extended automatically. To set a date, convert it with the function of the hashicorp/time provider, for example provider::time::rfc3339_parse(\"2030-10-10T00:00:00Z\").unix.",
			},
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Identity Service key identifier.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},

			"name": schema.StringAttribute{
				Required:    true,
				Description: "Name of the key. Changing it updates the key in place.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"tenant": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: tenantDescription,
				// Without a configured value keep the tenant Iris assigned. A value that is
				// only known at apply, or that differs from the state, replaces the key:
				// Iris cannot move a key between tenants.
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown(), stringplanmodifier.RequiresReplace()},
				Validators:    []validator.String{stringvalidator.LengthAtLeast(1), tenantValidator{}},
			},
			"token": schema.StringAttribute{
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				Computed:      true,
				Sensitive:     true,
				Description:   "Generated API key token, available only at creation and retained in Terraform state. It is stored unencrypted in the state file, because sensitive only hides it from command output, so keep the state in an encrypted backend with restricted access.",
			},
			"user_id": schema.StringAttribute{
				Optional:    true,
				Description: "The user that the key acts as. Optional: a key without a user acts as no user. Changing or removing the user replaces the key. Requires API key user binding to be enabled in the deployment. Administrators can set any user; any other caller can set only their own user ID.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
		},
	}
}

func (r *identityAPIKeyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configuredClient(req, "identity", &resp.Diagnostics)
}

var _ resource.ResourceWithValidateConfig = (*identityAPIKeyResource)(nil)

// ValidateConfig requires a grant while the configuration is still being checked. Terraform gives a
// validator a null set, not an empty one, when there is no grant block or a dynamic block has
// nothing to iterate over, and the size validators skip null, so such a key used to pass validation
// and planning and fail only when it was applied. A set that is unknown, such as a dynamic block over
// something that is created in the same apply, cannot be judged yet and is checked when it is known.
func (*identityAPIKeyResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var grants types.Set
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("grant"), &grants)...)
	if resp.Diagnostics.HasError() || grants.IsUnknown() {
		return
	}
	if grants.IsNull() || len(grants.Elements()) == 0 {
		resp.Diagnostics.AddAttributeError(path.Root("grant"), "Missing API key grants", "At least one grant block is required. A dynamic block with nothing to iterate over produces none.")
	}
}

var _ resource.ResourceWithModifyPlan = (*identityAPIKeyResource)(nil)

func (*identityAPIKeyResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	// A new key needs no plan-time checks. Iris rejects a past expiry on create
	// before anything exists, whereas failing here would block the whole
	// configuration once a fixed expires_at passes and the key leaves state.
	if req.Plan.Raw.IsNull() || req.State.Raw.IsNull() {
		return
	}
	var planned, previous IdentityAPIKeyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &planned)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &previous)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Changing the expiry, or replacing the key through its user, must not end
	// with an expiry Iris rejects after the old key has already been deleted.
	changingExpiry := !planned.ExpiresAt.Equal(previous.ExpiresAt) || !planned.UserID.Equal(previous.UserID)
	if value := planned.ExpiresAt.ValueInt64(); changingExpiry && !planned.ExpiresAt.IsUnknown() && value != 0 && value <= time.Now().Unix() {
		resp.Diagnostics.AddAttributeError(path.Root("expires_at"), "Invalid API key expiration", "expires_at must be a future Unix timestamp or 0 for a key that never expires.")
	}
	// A new tenant, or one only known at apply, replaces the key. Terraform deletes
	// the old key first, and Iris rejects the new one unless every granted store
	// belongs to the new tenant, which the provider cannot check.
	if !planned.Tenant.Equal(previous.Tenant) {
		resp.Diagnostics.AddAttributeWarning(path.Root("tenant"), "Changing the tenant replaces the key", "Terraform deletes the current key before it creates the new one, and Iris rejects the new key unless every store in its grants belongs to the new tenant, which would leave no key. Change the tenant together with the grants, and consider `lifecycle { create_before_destroy = true }` so a rejected replacement keeps the current key.")
	}
}
