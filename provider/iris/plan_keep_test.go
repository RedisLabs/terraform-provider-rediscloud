package iris

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

func TestKeepStateKeepsAValueOnlyWhereItCannotChange(t *testing.T) {
	ctx := context.Background()
	r := NewAgentMemoryResource().(*agentMemoryResource)
	stored := func(extra map[string]attr.Value) map[string]attr.Value {
		values := map[string]attr.Value{"name": types.StringValue("before"), "state": types.StringValue(storeReady), "ownership_mode": types.StringValue("INHERIT")}
		for name, value := range extra {
			values[name] = value
		}
		return values
	}
	summarization := keepUnlessChanged(summarizationSettings...)
	ownership := keepUnlessChanged("ownership_mode")
	for _, tc := range []struct {
		name     string
		modifier keepState
		stored   map[string]attr.Value // the store as last read; nil means it is being created
		given    map[string]attr.Value // the configuration
		keeps    bool
	}{
		{"a rename leaves a grouped setting alone", summarization, stored(nil), map[string]attr.Value{"name": types.StringValue("after")}, true},
		{"a configured change of a sibling moves it", summarization, stored(map[string]attr.Value{"summarization_enabled": types.BoolValue(true)}), map[string]attr.Value{"summarization_enabled": types.BoolValue(false)}, false},
		{"the first value of a group that had none moves it", summarization, stored(nil), map[string]attr.Value{"summarization_enabled": types.BoolValue(false)}, false},
		{"a sibling that is configured as before does not", summarization, stored(map[string]attr.Value{"summarization_enabled": types.BoolValue(true)}), map[string]attr.Value{"summarization_enabled": types.BoolValue(true)}, true},
		{"a sibling that is configured unknown might", summarization, stored(nil), map[string]attr.Value{"summarization_event_threshold": types.Int64Unknown()}, false},
		{"a rename leaves the derived ownership alone", ownership, stored(nil), map[string]attr.Value{"name": types.StringValue("after")}, true},
		{"a change of another setting does too", ownership, stored(nil), map[string]attr.Value{"name": types.StringValue("after"), "summarization_enabled": types.BoolValue(true)}, true},
		{"the setting it derives from changes", ownership, stored(nil), map[string]attr.Value{"ownership_mode": types.StringValue("STORE_POLICY")}, false},
		{"the setting it derives from is configured as before", ownership, stored(nil), map[string]attr.Value{"ownership_mode": types.StringValue("INHERIT")}, true},
		{"the setting it derives from is configured unknown", ownership, stored(nil), map[string]attr.Value{"ownership_mode": types.StringUnknown()}, false},
		{"the setting it derives from is omitted", ownership, stored(nil), map[string]attr.Value{"name": types.StringValue("after")}, true},
		{"nothing is kept on creation", ownership, nil, map[string]attr.Value{"name": types.StringValue("new")}, false},
		{"a ready store keeps its status", keepWhileReady(), stored(nil), map[string]attr.Value{"name": types.StringValue("after")}, true},
		{"a store that is provisioning does not", keepWhileReady(), stored(map[string]attr.Value{"state": types.StringValue("PROVISIONING")}), map[string]attr.Value{"name": types.StringValue("after")}, false},
		{"a store with a failure does not", keepWhileReady(), stored(map[string]attr.Value{"failure_message": types.StringValue("no capacity")}), map[string]attr.Value{"name": types.StringValue("after")}, false},
		{"a store with a failure time does not", keepWhileReady(), stored(map[string]attr.Value{"failure_occurred_at": types.StringValue("2026-12-01T00:00:00Z")}), map[string]attr.Value{"name": types.StringValue("after")}, false},
		{"nothing is kept on creation of a status", keepWhileReady(), nil, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config, plan := objects(t, r, tc.given)
			state := tfsdk.State{Schema: config.Schema, Raw: tftypes.NewValue(config.Schema.Type().TerraformType(ctx), nil)}
			if tc.stored != nil {
				previous, _ := objects(t, r, tc.stored)
				state = tfsdk.State(previous)
			}
			require.Equal(t, tc.keeps, tc.modifier.keeps(ctx, state, plan, config))

			// The typed modifiers apply the same decision, and only to a value that is unknown.
			resp := planmodifier.StringResponse{PlanValue: types.StringUnknown()}
			tc.modifier.PlanModifyString(ctx, planmodifier.StringRequest{Config: config, Plan: plan, State: state, PlanValue: types.StringUnknown(), StateValue: types.StringValue("kept")}, &resp)
			require.Equal(t, tc.keeps, resp.PlanValue.Equal(types.StringValue("kept")))
			resp = planmodifier.StringResponse{PlanValue: types.StringValue("configured")}
			tc.modifier.PlanModifyString(ctx, planmodifier.StringRequest{Config: config, Plan: plan, State: state, PlanValue: types.StringValue("configured"), StateValue: types.StringValue("kept")}, &resp)
			require.Equal(t, types.StringValue("configured"), resp.PlanValue, "a value that is not unknown is never replaced")
		})
	}
}
