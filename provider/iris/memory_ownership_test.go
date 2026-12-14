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

func ownershipObject(mode types.String, enabled types.Bool, source types.String) types.Object {
	return types.ObjectValueMust(ownershipAttrTypes, map[string]attr.Value{"mode": mode, "enabled": enabled, "source": source})
}

func TestOwnershipFromAPI(t *testing.T) {
	mode, source, enabled := "INHERIT", "GLOBAL", false
	require.True(t, types.ObjectNull(ownershipAttrTypes).Equal(ownershipFromAPI(nil)))
	require.True(t, ownershipObject(types.StringValue("INHERIT"), types.BoolValue(false), types.StringValue("GLOBAL")).Equal(
		ownershipFromAPI(&memoryOwnership{Mode: &mode, Enabled: &enabled, Source: &source})))
	require.True(t, ownershipObject(types.StringValue("INHERIT"), types.BoolNull(), types.StringNull()).Equal(
		ownershipFromAPI(&memoryOwnership{Mode: &mode})), "settings Iris omits are null")
}

func TestOwnershipModeOf(t *testing.T) {
	require.Equal(t, types.StringValue("ENABLED"), ownershipModeOf(ownershipObject(types.StringValue("ENABLED"), types.BoolNull(), types.StringNull())))
	require.True(t, ownershipModeOf(types.ObjectNull(ownershipAttrTypes)).IsNull())
	require.True(t, ownershipModeOf(types.ObjectUnknown(ownershipAttrTypes)).IsUnknown())
	require.True(t, ownershipModeOf(types.Object{}).IsNull(), "a model that was never set holds a null ownership")
}

func TestOwnershipFollowsItsMode(t *testing.T) {
	ctx := context.Background()
	inherit := ownershipObject(types.StringValue("INHERIT"), types.BoolValue(false), types.StringValue("GLOBAL"))
	none := types.ObjectNull(ownershipAttrTypes)
	stateExists := tfsdk.State{Raw: tftypes.NewValue(tftypes.Object{AttributeTypes: map[string]tftypes.Type{}}, map[string]tftypes.Value{})}
	for _, tc := range []struct {
		name         string
		stored       types.Object
		config, plan types.Object
		want         types.Object
	}{
		{"left out of the configuration keeps what the store has", inherit, types.ObjectNull(ownershipAttrTypes), types.ObjectUnknown(ownershipAttrTypes), inherit},
		{"the same mode keeps the policy that follows from it", inherit,
			ownershipObject(types.StringValue("INHERIT"), types.BoolNull(), types.StringNull()),
			ownershipObject(types.StringValue("INHERIT"), types.BoolUnknown(), types.StringUnknown()), inherit},
		{"a mode that is left out is taken from the store, with its policy", inherit,
			ownershipObject(types.StringNull(), types.BoolNull(), types.StringNull()),
			ownershipObject(types.StringUnknown(), types.BoolUnknown(), types.StringUnknown()), inherit},
		{"a different mode leaves the policy to the apply", inherit,
			ownershipObject(types.StringValue("ENABLED"), types.BoolNull(), types.StringNull()),
			ownershipObject(types.StringValue("ENABLED"), types.BoolUnknown(), types.StringUnknown()),
			ownershipObject(types.StringValue("ENABLED"), types.BoolUnknown(), types.StringUnknown())},
		// A mode that comes from another resource's output is not known during planning, and the apply may
		// resolve it to a mode other than the stored one, so what follows from it is left to the apply too.
		{"a mode that is not known yet leaves the policy to the apply", inherit,
			ownershipObject(types.StringUnknown(), types.BoolNull(), types.StringNull()),
			ownershipObject(types.StringUnknown(), types.BoolUnknown(), types.StringUnknown()),
			ownershipObject(types.StringUnknown(), types.BoolUnknown(), types.StringUnknown())},
		{"a store with no ownership leaves everything to the apply", none,
			ownershipObject(types.StringValue("ENABLED"), types.BoolNull(), types.StringNull()),
			ownershipObject(types.StringValue("ENABLED"), types.BoolUnknown(), types.StringUnknown()),
			ownershipObject(types.StringValue("ENABLED"), types.BoolUnknown(), types.StringUnknown())},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := planmodifier.ObjectRequest{State: stateExists, ConfigValue: tc.config, PlanValue: tc.plan, StateValue: tc.stored}
			resp := planmodifier.ObjectResponse{PlanValue: tc.plan}
			keepNestedFollowing("mode", "enabled", "source").PlanModifyObject(ctx, req, &resp)
			require.True(t, tc.want.Equal(resp.PlanValue), "got %s, want %s", resp.PlanValue, tc.want)
		})
	}
}
