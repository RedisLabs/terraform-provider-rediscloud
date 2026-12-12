package iris

import (
	"context"
	"maps"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// Terraform marks every computed attribute that the configuration leaves unset as unknown as soon
// as anything else changes, so renaming a store would plan its ownership policy, summarization
// settings and endpoints as "known after apply". The schema keeps the current value of each setting
// with UseStateForUnknown where only the configuration can change it. keepState is for the values
// that something else can change, and keepNested for a nested attribute that Iris stores as one
// object. A value that is planned and then differs after apply fails the whole apply, which is worse
// than a noisy plan.

// storeReady is the state in which Iris reports a usable store.
const storeReady = "READY"

// keepState is a plan modifier for a computed attribute that the configuration leaves unset. It
// keeps the value last read from Iris, unlike Terraform's default of leaving it unknown, when that
// value cannot change by the apply. It never applies to a new resource, and a replacement is planned
// again by Terraform against no prior state.
type keepState struct {
	// dependencies are the attributes this one is derived from or stored with. A configured change
	// to any of them leaves the value unknown. An unset attribute is not a change: it is unknown
	// in the plan only because it is computed.
	dependencies []string
	// whileReady keeps the value only for a store that is READY and reports no failure. The service
	// moves state, failure and endpoints by itself as a store recovers, and a prediction made for a
	// store that is not usable would be wrong when the apply waits for it to become ready.
	whileReady bool
}

// keepUnlessChanged keeps the value unless one of the named attributes changes in the configuration.
func keepUnlessChanged(dependencies ...string) keepState {
	return keepState{dependencies: dependencies}
}

// keepWhileReady keeps the value while the store is READY and has no failure.
func keepWhileReady() keepState { return keepState{whileReady: true} }

func (k keepState) Description(context.Context) string {
	if k.whileReady {
		return "Keeps the current value while the store is ready."
	}
	return "Keeps the current value unless a setting it depends on changes."
}

func (k keepState) MarkdownDescription(ctx context.Context) string { return k.Description(ctx) }

func (k keepState) keeps(ctx context.Context, state tfsdk.State, plan tfsdk.Plan, config tfsdk.Config) bool {
	if state.Raw.IsNull() || plan.Raw.IsNull() {
		return false
	}
	if k.whileReady {
		var status, failure, occurredAt types.String
		var diagnostics diag.Diagnostics
		diagnostics.Append(state.GetAttribute(ctx, path.Root("state"), &status)...)
		diagnostics.Append(state.GetAttribute(ctx, path.Root("failure_message"), &failure)...)
		diagnostics.Append(state.GetAttribute(ctx, path.Root("failure_occurred_at"), &occurredAt)...)
		return !diagnostics.HasError() && status.ValueString() == storeReady && failure.IsNull() && occurredAt.IsNull()
	}
	planned, stored, configured := map[string]tftypes.Value{}, map[string]tftypes.Value{}, map[string]tftypes.Value{}
	if plan.Raw.As(&planned) != nil || state.Raw.As(&stored) != nil || config.Raw.As(&configured) != nil {
		return false
	}
	for _, name := range k.dependencies {
		if planned[name].Equal(stored[name]) {
			continue
		}
		// Unknown with nothing configured is how Terraform marks a computed attribute, not a
		// change of its own. An unknown that comes from the configuration is a change.
		if !planned[name].IsKnown() && configured[name].IsNull() {
			continue
		}
		return false
	}
	return true
}

var (
	_ planmodifier.String = keepState{}
	_ planmodifier.Bool   = keepState{}
	_ planmodifier.Int64  = keepState{}
	_ planmodifier.Set    = keepState{}
)

func (k keepState) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.PlanValue.IsUnknown() && k.keeps(ctx, req.State, req.Plan, req.Config) {
		resp.PlanValue = req.StateValue
	}
}

func (k keepState) PlanModifyBool(ctx context.Context, req planmodifier.BoolRequest, resp *planmodifier.BoolResponse) {
	if req.PlanValue.IsUnknown() && k.keeps(ctx, req.State, req.Plan, req.Config) {
		resp.PlanValue = req.StateValue
	}
}

func (k keepState) PlanModifyInt64(ctx context.Context, req planmodifier.Int64Request, resp *planmodifier.Int64Response) {
	if req.PlanValue.IsUnknown() && k.keeps(ctx, req.State, req.Plan, req.Config) {
		resp.PlanValue = req.StateValue
	}
}

func (k keepState) PlanModifySet(ctx context.Context, req planmodifier.SetRequest, resp *planmodifier.SetResponse) {
	if req.PlanValue.IsUnknown() && k.keeps(ctx, req.State, req.Plan, req.Config) {
		resp.PlanValue = req.StateValue
	}
}

// keepNestedState is a plan modifier for a computed nested attribute that Iris stores and replaces as
// one object, such as the summarization settings.
//
//   - Left out of the configuration, the object is kept as it is, null included, because nothing
//     writes it.
//   - Configured in part, the settings that were left out keep their values when the store already
//     has the object, since the provider sends those values again when it writes the group. When the
//     store has no such object they stay unknown: the first write of a group makes Iris fill in the
//     settings that were not sent, such as the summarization trigger strategy, and a value that
//     was planned as null would then differ after apply.
//   - An unknown configuration is left alone.
type keepNestedState struct{}

// keepNested keeps what Iris stores for a nested attribute that the configuration leaves out in part.
func keepNested() keepNestedState { return keepNestedState{} }

func (keepNestedState) Description(context.Context) string {
	return "Keeps the settings that are left out when the store already has them."
}

func (k keepNestedState) MarkdownDescription(ctx context.Context) string { return k.Description(ctx) }

var _ planmodifier.Object = keepNestedState{}

func (keepNestedState) PlanModifyObject(ctx context.Context, req planmodifier.ObjectRequest, resp *planmodifier.ObjectResponse) {
	if req.State.Raw.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if req.PlanValue.IsUnknown() {
		resp.PlanValue = req.StateValue
		return
	}
	if req.PlanValue.IsNull() || req.StateValue.IsNull() || req.StateValue.IsUnknown() {
		return
	}
	resp.PlanValue = fillFromState(ctx, req.PlanValue, req.StateValue)
}

// fillFromState replaces the settings of plan that are unknown with those of state, and does the same
// inside nested objects.
func fillFromState(ctx context.Context, plan, state types.Object) types.Object {
	attributes := maps.Clone(plan.Attributes())
	stored := state.Attributes()
	for name, value := range attributes {
		previous, ok := stored[name]
		if !ok {
			continue
		}
		if value.IsUnknown() {
			attributes[name] = previous
			continue
		}
		planned, isObject := value.(types.Object)
		earlier, wasObject := previous.(types.Object)
		if isObject && wasObject && !planned.IsNull() && !earlier.IsNull() && !earlier.IsUnknown() {
			attributes[name] = fillFromState(ctx, planned, earlier)
		}
	}
	return types.ObjectValueMust(plan.AttributeTypes(ctx), attributes)
}
