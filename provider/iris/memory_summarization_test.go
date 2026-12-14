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

func eventCountObject(threshold, retain types.Int64) types.Object {
	return types.ObjectValueMust(eventCountAttrTypes, map[string]attr.Value{"threshold": threshold, "retain_count": retain})
}

func summarizationObject(enabled types.Bool, strategy types.String, event types.Object) types.Object {
	return types.ObjectValueMust(summarizationAttrTypes, map[string]attr.Value{"enabled": enabled, "trigger_strategy": strategy, "event_count": event})
}

func TestSummarizationFromAPI(t *testing.T) {
	enabled, strategy, threshold, retain := true, "EVENT_COUNT", int64(20), int64(10)
	for _, tc := range []struct {
		name string
		api  *memorySummarization
		want types.Object
	}{
		{"none", nil, types.ObjectNull(summarizationAttrTypes)},
		{"without an event count", &memorySummarization{Enabled: &enabled, TriggerStrategy: &strategy},
			summarizationObject(types.BoolValue(true), types.StringValue("EVENT_COUNT"), types.ObjectNull(eventCountAttrTypes))},
		{"complete", &memorySummarization{Enabled: &enabled, TriggerStrategy: &strategy, EventCount: &memoryEventCount{Threshold: &threshold, RetainCount: &retain}},
			summarizationObject(types.BoolValue(true), types.StringValue("EVENT_COUNT"), eventCountObject(types.Int64Value(20), types.Int64Value(10)))},
		{"settings Iris omits are null", &memorySummarization{EventCount: &memoryEventCount{Threshold: &threshold}},
			summarizationObject(types.BoolNull(), types.StringNull(), eventCountObject(types.Int64Value(20), types.Int64Null()))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.True(t, tc.want.Equal(summarizationFromAPI(tc.api)))
		})
	}
}

func TestSummarizationValuesFlattenNullAndUnknownGroups(t *testing.T) {
	complete := summarizationValuesOf(summarizationObject(types.BoolValue(true), types.StringValue("EVENT_COUNT"), eventCountObject(types.Int64Value(20), types.Int64Value(10))))
	require.Equal(t, summarizationValues{Enabled: types.BoolValue(true), TriggerStrategy: types.StringValue("EVENT_COUNT"), Threshold: types.Int64Value(20), RetainCount: types.Int64Value(10)}, complete)

	null := summarizationValuesOf(types.ObjectNull(summarizationAttrTypes))
	require.True(t, null.Enabled.IsNull() && null.TriggerStrategy.IsNull() && null.Threshold.IsNull() && null.RetainCount.IsNull())

	unknown := summarizationValuesOf(types.ObjectUnknown(summarizationAttrTypes))
	require.True(t, unknown.Enabled.IsUnknown() && unknown.TriggerStrategy.IsUnknown() && unknown.Threshold.IsUnknown() && unknown.RetainCount.IsUnknown())

	// An event count that is unknown leaves both counts unknown, while the settings beside it are known.
	partial := summarizationValuesOf(summarizationObject(types.BoolValue(false), types.StringNull(), types.ObjectUnknown(eventCountAttrTypes)))
	require.Equal(t, types.BoolValue(false), partial.Enabled)
	require.True(t, partial.Threshold.IsUnknown() && partial.RetainCount.IsUnknown())
}

func TestKeepNestedStateFillsOnlyWhatTheConfigurationLeavesOut(t *testing.T) {
	ctx := context.Background()
	existing := summarizationObject(types.BoolValue(true), types.StringValue("EVENT_COUNT"), eventCountObject(types.Int64Value(20), types.Int64Value(10)))
	none := types.ObjectNull(summarizationAttrTypes)
	unknownEvent := types.ObjectUnknown(eventCountAttrTypes)
	stateExists := tfsdk.State{Raw: tftypes.NewValue(tftypes.Object{AttributeTypes: map[string]tftypes.Type{}}, map[string]tftypes.Value{})}
	creating := tfsdk.State{Raw: tftypes.NewValue(tftypes.Object{AttributeTypes: map[string]tftypes.Type{}}, nil)}
	for _, tc := range []struct {
		name         string
		state        tfsdk.State
		stored       types.Object // what the store has
		config, plan types.Object // plan is the configuration with its unset settings unknown
		want         types.Object
	}{
		{"left out of the configuration keeps what the store has", stateExists, existing, types.ObjectNull(summarizationAttrTypes), types.ObjectUnknown(summarizationAttrTypes), existing},
		{"left out of the configuration keeps a store that has none", stateExists, none, types.ObjectNull(summarizationAttrTypes), types.ObjectUnknown(summarizationAttrTypes), none},
		{"configured in part takes the rest from the store", stateExists, existing,
			summarizationObject(types.BoolValue(false), types.StringNull(), types.ObjectNull(eventCountAttrTypes)),
			summarizationObject(types.BoolValue(false), types.StringUnknown(), unknownEvent),
			summarizationObject(types.BoolValue(false), types.StringValue("EVENT_COUNT"), eventCountObject(types.Int64Value(20), types.Int64Value(10)))},
		{"a count configured alone takes the other count from the store", stateExists, existing,
			summarizationObject(types.BoolNull(), types.StringNull(), eventCountObject(types.Int64Value(50), types.Int64Null())),
			summarizationObject(types.BoolUnknown(), types.StringUnknown(), eventCountObject(types.Int64Value(50), types.Int64Unknown())),
			summarizationObject(types.BoolValue(true), types.StringValue("EVENT_COUNT"), eventCountObject(types.Int64Value(50), types.Int64Value(10)))},
		{"configured in part for a store that has none stays unknown", stateExists, none,
			summarizationObject(types.BoolValue(false), types.StringNull(), types.ObjectNull(eventCountAttrTypes)),
			summarizationObject(types.BoolValue(false), types.StringUnknown(), unknownEvent),
			summarizationObject(types.BoolValue(false), types.StringUnknown(), unknownEvent)},
		{"nothing is kept on creation", creating, existing, types.ObjectNull(summarizationAttrTypes), types.ObjectUnknown(summarizationAttrTypes), types.ObjectUnknown(summarizationAttrTypes)},
		{"an unknown configuration is left alone", stateExists, existing, types.ObjectUnknown(summarizationAttrTypes), types.ObjectUnknown(summarizationAttrTypes), types.ObjectUnknown(summarizationAttrTypes)},
		// Another resource's output is not known during planning, and the apply may resolve it to a value that
		// differs from the one in the store. A plan that kept the stored value would send no update for it.
		{"a count set to a value that is not known yet stays unknown", stateExists, existing,
			summarizationObject(types.BoolNull(), types.StringNull(), eventCountObject(types.Int64Unknown(), types.Int64Null())),
			summarizationObject(types.BoolUnknown(), types.StringUnknown(), eventCountObject(types.Int64Unknown(), types.Int64Unknown())),
			summarizationObject(types.BoolValue(true), types.StringValue("EVENT_COUNT"), eventCountObject(types.Int64Unknown(), types.Int64Value(10)))},
		{"an event count set to a value that is not known yet stays unknown", stateExists, existing,
			summarizationObject(types.BoolNull(), types.StringNull(), unknownEvent),
			summarizationObject(types.BoolUnknown(), types.StringUnknown(), unknownEvent),
			summarizationObject(types.BoolValue(true), types.StringValue("EVENT_COUNT"), unknownEvent)},
		{"a flag set to a value that is not known yet stays unknown", stateExists, existing,
			summarizationObject(types.BoolUnknown(), types.StringNull(), types.ObjectNull(eventCountAttrTypes)),
			summarizationObject(types.BoolUnknown(), types.StringUnknown(), unknownEvent),
			summarizationObject(types.BoolUnknown(), types.StringValue("EVENT_COUNT"), eventCountObject(types.Int64Value(20), types.Int64Value(10)))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := planmodifier.ObjectRequest{State: tc.state, ConfigValue: tc.config, PlanValue: tc.plan, StateValue: tc.stored}
			resp := planmodifier.ObjectResponse{PlanValue: tc.plan}
			keepNested().PlanModifyObject(ctx, req, &resp)
			require.True(t, tc.want.Equal(resp.PlanValue), "got %s, want %s", resp.PlanValue, tc.want)
		})
	}
}
