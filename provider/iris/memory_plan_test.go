package iris

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

func TestStoreGroupsRequireExplicitCreationFlags(t *testing.T) {
	ctx := context.Background()
	r := NewAgentMemoryResource().(*agentMemoryResource)
	builtIn, d := types.SetValueFrom(ctx, builtInDetectorElementType, []BuiltInDetectorModel{{ID: types.StringValue("email"), Enabled: types.BoolValue(true)}})
	require.False(t, d.HasError())
	custom, d := types.SetValueFrom(ctx, customDetectorElementType, []CustomDetectorModel{{Name: types.StringValue("private"), Enabled: types.BoolValue(true), Pattern: types.StringValue("secret")}})
	require.False(t, d.HasError())
	for _, tc := range []struct {
		name   string
		values map[string]attr.Value
	}{
		{"summary_threshold", map[string]attr.Value{"summarization": summarizationObject(types.BoolNull(), types.StringNull(), eventCountObject(types.Int64Value(100), types.Int64Null()))}},
		{"summary_trigger", map[string]attr.Value{"summarization": summarizationObject(types.BoolNull(), types.StringValue("EVENT_COUNT"), types.ObjectNull(eventCountAttrTypes))}},
		{"summary_incomplete", map[string]attr.Value{"summarization": summarizationObject(types.BoolValue(true), types.StringNull(), types.ObjectNull(eventCountAttrTypes))}},
		{"semantic_prompt", map[string]attr.Value{"exclusions": exclusionsObject(types.BoolNull(), semanticObject(types.BoolNull(), types.StringValue("private data")), types.ObjectNull(builtInDetectorsAttrTypes), types.ObjectNull(customDetectorsAttrTypes))}},
		{"built_in_detectors", map[string]attr.Value{"exclusions": exclusionsObject(types.BoolNull(), types.ObjectNull(semanticAttrTypes), builtInDetectorsObject(types.BoolNull(), builtIn), types.ObjectNull(customDetectorsAttrTypes))}},
		{"custom_detectors", map[string]attr.Value{"exclusions": exclusionsObject(types.BoolNull(), types.ObjectNull(semanticAttrTypes), types.ObjectNull(builtInDetectorsAttrTypes), customDetectorsObject(types.BoolNull(), custom))}},
		{"child_group", map[string]attr.Value{"exclusions": exclusionsObject(types.BoolNull(), types.ObjectNull(semanticAttrTypes), types.ObjectNull(builtInDetectorsAttrTypes), customDetectorsObject(types.BoolValue(false), types.SetNull(customDetectorElementType)))}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config, plan := objects(t, r, tc.values)
			state := tfsdk.State{Schema: config.Schema, Raw: tftypes.NewValue(config.Schema.Type().TerraformType(ctx), nil)}
			resp := resource.ModifyPlanResponse{Plan: plan}
			r.ModifyPlan(ctx, resource.ModifyPlanRequest{Config: config, Plan: plan, State: state}, &resp)
			require.True(t, resp.Diagnostics.HasError(), "missing creation flags must fail during planning")
			for _, enabled := range []bool{true, false} {
				previous, _ := objects(t, r, map[string]attr.Value{
					"summarization": summarizationObject(types.BoolValue(enabled), types.StringValue("EVENT_COUNT"), eventCountObject(types.Int64Value(100), types.Int64Null())),
					"exclusions": exclusionsObject(types.BoolValue(enabled), semanticObject(types.BoolValue(enabled), types.StringNull()),
						builtInDetectorsObject(types.BoolValue(enabled), types.SetNull(builtInDetectorElementType)), customDetectorsObject(types.BoolValue(enabled), types.SetNull(customDetectorElementType))),
				})
				resp = resource.ModifyPlanResponse{Plan: plan}
				r.ModifyPlan(ctx, resource.ModifyPlanRequest{Config: config, Plan: plan, State: tfsdk.State(previous)}, &resp)
				require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
			}
		})
	}
	// Iris defaults the trigger strategy to EVENT_COUNT, so enabling summarization
	// with a threshold must not also require configuring the strategy.
	config, plan := objects(t, r, map[string]attr.Value{"summarization": summarizationObject(types.BoolValue(true), types.StringNull(), eventCountObject(types.Int64Value(20), types.Int64Null()))})
	resp := resource.ModifyPlanResponse{Plan: plan}
	r.ModifyPlan(ctx, resource.ModifyPlanRequest{Config: config, Plan: plan, State: tfsdk.State{Raw: tftypes.NewValue(config.Schema.Type().TerraformType(ctx), nil), Schema: config.Schema}}, &resp)
	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
	// Explicitly configuring inactive groups is legitimate, as are unknown flags.
	for _, flag := range []types.Bool{types.BoolValue(false), types.BoolUnknown()} {
		config, plan := objects(t, r, map[string]attr.Value{"exclusions": exclusionsObject(flag, types.ObjectNull(semanticAttrTypes), builtInDetectorsObject(flag, builtIn), types.ObjectNull(customDetectorsAttrTypes))})
		resp := resource.ModifyPlanResponse{Plan: plan}
		r.ModifyPlan(ctx, resource.ModifyPlanRequest{Config: config, Plan: plan, State: tfsdk.State{Raw: tftypes.NewValue(config.Schema.Type().TerraformType(ctx), nil), Schema: config.Schema}}, &resp)
		require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
	}
}

// Changing a store's classification provider replaces the store, so a value that is not
// known until apply must be rejected for a store that has one: planning an update could
// turn into a replacement, and planning a replacement could destroy a store needlessly.
func TestUnknownClassificationProviderIsRejectedForAnExistingProvider(t *testing.T) {
	ctx := context.Background()
	r := NewAgentMemoryResource().(*agentMemoryResource)
	existing := map[string]attr.Value{"classification_provider": types.StringValue("openai"), "classification_model": types.StringValue("small")}
	unknown := map[string]attr.Value{"classification_provider": types.StringUnknown(), "classification_model": types.StringValue("small")}
	for _, tc := range []struct {
		name            string
		previous, given map[string]attr.Value
		rejected        bool
	}{
		{"unknown replacing an existing provider", existing, unknown, true},
		{"unknown on a store without classification", nil, unknown, false},
		{"unchanged known provider", existing, existing, false},
		{"omitted provider inherits the existing one", existing, map[string]attr.Value{"classification_model": types.StringValue("small")}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config, plan := objects(t, r, tc.given)
			previous, _ := objects(t, r, tc.previous)
			resp := resource.ModifyPlanResponse{Plan: plan}
			r.ModifyPlan(ctx, resource.ModifyPlanRequest{Config: config, Plan: plan, State: tfsdk.State(previous)}, &resp)
			if !tc.rejected {
				require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
				return
			}
			require.True(t, resp.Diagnostics.HasError(), "an unknown provider for an existing one must fail during planning")
			require.Equal(t, "Unknown classification provider", resp.Diagnostics.Errors()[0].Summary())
		})
	}
}
