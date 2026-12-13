package iris

import (
	"context"
	"maps"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Terraform marks every computed attribute that the configuration leaves unset as unknown as soon
// as anything else changes, so renaming a store would plan its ownership policy, summarization
// settings and endpoints as "known after apply". The schema keeps the current value of each setting
// with UseStateForUnknown where only the configuration can change it. keepState is for the status
// attributes that the service changes by itself, and keepNested for a nested attribute that Iris
// stores as one object. A value that is planned and then differs after apply fails the whole apply,
// which is worse than a noisy plan.

// storeReady is the state in which Iris reports a usable store.
const storeReady = "READY"

// keepState is a plan modifier for a computed status attribute that the configuration leaves unset. It
// keeps the value last read from Iris, unlike Terraform's default of leaving it unknown, while the store
// is READY and reports no failure. The service moves state, failure and endpoints by itself as a store
// recovers, and a prediction made for a store that is not usable would be wrong when the apply waits for
// it to become ready. It never applies to a new resource, and a replacement is planned again by Terraform
// against no prior state.
type keepState struct{}

// keepWhileReady keeps the value while the store is READY and has no failure.
func keepWhileReady() keepState { return keepState{} }

func (keepState) Description(context.Context) string {
	return "Keeps the current value while the store is ready."
}

func (k keepState) MarkdownDescription(ctx context.Context) string { return k.Description(ctx) }

func (keepState) keeps(ctx context.Context, state tfsdk.State, plan tfsdk.Plan) bool {
	if state.Raw.IsNull() || plan.Raw.IsNull() {
		return false
	}
	var status, failure, occurredAt types.String
	var diagnostics diag.Diagnostics
	diagnostics.Append(state.GetAttribute(ctx, path.Root("state"), &status)...)
	diagnostics.Append(state.GetAttribute(ctx, path.Root("failure_message"), &failure)...)
	diagnostics.Append(state.GetAttribute(ctx, path.Root("failure_occurred_at"), &occurredAt)...)
	return !diagnostics.HasError() && status.ValueString() == storeReady && failure.IsNull() && occurredAt.IsNull()
}

var (
	_ planmodifier.String = keepState{}
	_ planmodifier.Set    = keepState{}
)

func (k keepState) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.PlanValue.IsUnknown() && k.keeps(ctx, req.State, req.Plan) {
		resp.PlanValue = req.StateValue
	}
}

func (k keepState) PlanModifySet(ctx context.Context, req planmodifier.SetRequest, resp *planmodifier.SetResponse) {
	if req.PlanValue.IsUnknown() && k.keeps(ctx, req.State, req.Plan) {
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
//   - An unknown configuration is left alone, and so is a setting that the configuration sets to a value
//     that is not known during planning, such as another resource's output: the apply may resolve it to
//     a value that differs from the one in state. Only a setting that the configuration omits is filled.
type keepNestedState struct {
	// input names a setting of the object that other settings are derived from. Empty when none is.
	input string
	// followers are the settings that Iris derives from input, such as the ownership policy that follows
	// from its mode. They keep their values only while input is unchanged: a different input gives a
	// different result, which only the apply can tell.
	followers []string
}

// keepNested keeps what Iris stores for a nested attribute that the configuration leaves out in part.
func keepNested() keepNestedState { return keepNestedState{} }

// keepNestedFollowing is keepNested for an object whose followers are derived from its input setting.
func keepNestedFollowing(input string, followers ...string) keepNestedState {
	return keepNestedState{input: input, followers: followers}
}

func (keepNestedState) Description(context.Context) string {
	return "Keeps the settings that are left out when the store already has them."
}

func (k keepNestedState) MarkdownDescription(ctx context.Context) string { return k.Description(ctx) }

var _ planmodifier.Object = keepNestedState{}

func (k keepNestedState) PlanModifyObject(ctx context.Context, req planmodifier.ObjectRequest, resp *planmodifier.ObjectResponse) {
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
	// An input that is left out is unknown here and does not count as a change. An input that the
	// configuration sets to a value that is not known yet is unknown too, but it may change at apply, and
	// then so may what follows from it.
	var derived []string
	if input, ok := req.PlanValue.Attributes()[k.input]; ok {
		if input.IsUnknown() && !omitted(req.ConfigValue, k.input) || !input.IsUnknown() && !input.Equal(req.StateValue.Attributes()[k.input]) {
			derived = k.followers
		}
	}
	resp.PlanValue = fillFromState(ctx, req.PlanValue, req.StateValue, req.ConfigValue, derived)
}

// omitted reports whether the configuration leaves out the setting of an object. A setting that the
// configuration sets to a value that is not known yet is not omitted, nor is any setting of an object
// that is not known yet. Terraform plans both kinds of setting as unknown, and only the omitted one is
// the provider's to fill.
func omitted(config types.Object, name string) bool {
	if config.IsUnknown() {
		return false
	}
	if config.IsNull() {
		return true
	}
	value, ok := config.Attributes()[name]
	return !ok || value.IsNull()
}

// fillFromState replaces the settings of plan that the configuration leaves out and that are unknown
// with those of state, except the named ones, and does the same inside nested objects. An unknown
// setting that the configuration sets stays unknown, because the apply may resolve it to a value that
// differs from the one in state, and a plan that kept the old value would then send no update. This is
// the rule of the framework's own UseStateForUnknown, which does nothing for an unknown configuration.
func fillFromState(ctx context.Context, plan, state, config types.Object, except []string) types.Object {
	attributes := maps.Clone(plan.Attributes())
	stored := state.Attributes()
	for name, value := range attributes {
		previous, ok := stored[name]
		if !ok || slices.Contains(except, name) {
			continue
		}
		if value.IsUnknown() {
			if omitted(config, name) {
				attributes[name] = previous
			}
			continue
		}
		planned, isObject := value.(types.Object)
		earlier, wasObject := previous.(types.Object)
		if isObject && wasObject && !planned.IsNull() && !earlier.IsNull() && !earlier.IsUnknown() {
			// A null or missing configuration of the object is a zero Object, which holds no settings.
			nested, _ := config.Attributes()[name].(types.Object)
			attributes[name] = fillFromState(ctx, planned, earlier, nested, nil)
		}
	}
	return types.ObjectValueMust(plan.AttributeTypes(ctx), attributes)
}
