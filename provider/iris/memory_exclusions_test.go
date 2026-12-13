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

func semanticObject(enabled types.Bool, prompt types.String) types.Object {
	return types.ObjectValueMust(semanticAttrTypes, map[string]attr.Value{"enabled": enabled, "prompt": prompt})
}

func builtInDetectorsObject(enabled types.Bool, detectors types.Set) types.Object {
	return types.ObjectValueMust(builtInDetectorsAttrTypes, map[string]attr.Value{"enabled": enabled, "detectors": detectors})
}

func customDetectorsObject(enabled types.Bool, detectors types.Set) types.Object {
	return types.ObjectValueMust(customDetectorsAttrTypes, map[string]attr.Value{"enabled": enabled, "detectors": detectors})
}

func exclusionsObject(enabled types.Bool, semantic, builtIn, custom types.Object) types.Object {
	return types.ObjectValueMust(exclusionsAttrTypes, map[string]attr.Value{"enabled": enabled, "semantic": semantic, "built_in_detectors": builtIn, "custom_detectors": custom})
}

func builtInDetectorSet(t *testing.T, models ...BuiltInDetectorModel) types.Set {
	t.Helper()
	set, d := types.SetValueFrom(context.Background(), builtInDetectorElementType, models)
	require.False(t, d.HasError(), d)
	return set
}

func customDetectorSet(t *testing.T, models ...CustomDetectorModel) types.Set {
	t.Helper()
	set, d := types.SetValueFrom(context.Background(), customDetectorElementType, models)
	require.False(t, d.HasError(), d)
	return set
}

func TestExclusionsFromAPI(t *testing.T) {
	ctx := context.Background()
	enabled, prompt, action := true, "mask account numbers", "DROP"
	email := builtInDetectorSet(t, BuiltInDetectorModel{ID: types.StringValue("email"), Enabled: types.BoolValue(true), Action: types.StringValue("DROP")})
	secret := customDetectorSet(t, CustomDetectorModel{Name: types.StringValue("secret"), Enabled: types.BoolValue(true), Action: types.StringNull(), Pattern: types.StringValue("secret[0-9]+")})

	none, d := exclusionsFromAPI(ctx, nil)
	require.False(t, d.HasError(), d)
	require.True(t, types.ObjectNull(exclusionsAttrTypes).Equal(none))

	only, d := exclusionsFromAPI(ctx, &memoryExclusions{Enabled: &enabled})
	require.False(t, d.HasError(), d)
	require.True(t, exclusionsObject(types.BoolValue(true), types.ObjectNull(semanticAttrTypes), types.ObjectNull(builtInDetectorsAttrTypes), types.ObjectNull(customDetectorsAttrTypes)).Equal(only),
		"parts that Iris does not have are null")

	full, d := exclusionsFromAPI(ctx, &memoryExclusions{
		Enabled:          &enabled,
		Semantic:         &memorySemanticExclusions{Enabled: &enabled, Prompt: &prompt},
		BuiltInDetectors: &memoryBuiltInDetectors{Enabled: &enabled, Detectors: []memoryBuiltInDetector{{ID: "email", Enabled: true, Action: &action}}},
		CustomDetectors:  &memoryCustomDetectors{Enabled: &enabled, Detectors: []memoryCustomDetector{{Name: "secret", Enabled: true, Matcher: memoryMatcher{Kind: "REGEX", Regex: memoryRegex{Pattern: "secret[0-9]+"}}}}},
	})
	require.False(t, d.HasError(), d)
	require.True(t, exclusionsObject(types.BoolValue(true), semanticObject(types.BoolValue(true), types.StringValue(prompt)),
		builtInDetectorsObject(types.BoolValue(true), email), customDetectorsObject(types.BoolValue(true), secret)).Equal(full))

	empty, d := exclusionsFromAPI(ctx, &memoryExclusions{BuiltInDetectors: &memoryBuiltInDetectors{Enabled: &enabled}})
	require.False(t, d.HasError(), d)
	detectors := exclusionsValuesOf(empty).BuiltIn
	require.False(t, detectors.IsNull(), "a group without detectors holds an empty set, not a null one")
	require.Empty(t, detectors.Elements())
}

func TestExclusionsValuesFlattenNullAndUnknownGroups(t *testing.T) {
	email := builtInDetectorSet(t, BuiltInDetectorModel{ID: types.StringValue("email"), Enabled: types.BoolValue(true)})
	full := exclusionsValuesOf(exclusionsObject(types.BoolValue(true), semanticObject(types.BoolValue(false), types.StringValue("p")),
		builtInDetectorsObject(types.BoolValue(true), email), customDetectorsObject(types.BoolNull(), types.SetNull(customDetectorElementType))))
	require.Equal(t, types.BoolValue(true), full.Enabled)
	require.Equal(t, types.BoolValue(false), full.SemanticEnabled)
	require.Equal(t, types.StringValue("p"), full.SemanticPrompt)
	require.Equal(t, types.BoolValue(true), full.BuiltInEnabled)
	require.True(t, email.Equal(full.BuiltIn))
	require.True(t, full.CustomEnabled.IsNull() && full.Custom.IsNull())

	null := exclusionsValuesOf(types.ObjectNull(exclusionsAttrTypes))
	require.True(t, null.Enabled.IsNull() && null.SemanticEnabled.IsNull() && null.SemanticPrompt.IsNull() && null.BuiltInEnabled.IsNull() && null.BuiltIn.IsNull() && null.CustomEnabled.IsNull() && null.Custom.IsNull())

	unknown := exclusionsValuesOf(types.ObjectUnknown(exclusionsAttrTypes))
	require.True(t, unknown.Enabled.IsUnknown() && unknown.SemanticPrompt.IsUnknown() && unknown.BuiltIn.IsUnknown() && unknown.Custom.IsUnknown())

	// A part that is unknown leaves only its own settings unknown.
	part := exclusionsValuesOf(exclusionsObject(types.BoolValue(true), types.ObjectUnknown(semanticAttrTypes), types.ObjectUnknown(builtInDetectorsAttrTypes), types.ObjectNull(customDetectorsAttrTypes)))
	require.Equal(t, types.BoolValue(true), part.Enabled)
	require.True(t, part.SemanticEnabled.IsUnknown() && part.SemanticPrompt.IsUnknown() && part.BuiltInEnabled.IsUnknown() && part.BuiltIn.IsUnknown())
	require.True(t, part.CustomEnabled.IsNull() && part.Custom.IsNull())
}

func TestDetectorSelectionsAreReplacedOnlyWhenConfigured(t *testing.T) {
	email := builtInDetectorSet(t, BuiltInDetectorModel{ID: types.StringValue("email"), Enabled: types.BoolValue(true)})
	ssn := builtInDetectorSet(t, BuiltInDetectorModel{ID: types.StringValue("us-ssn"), Enabled: types.BoolValue(true)})
	none := types.SetValueMust(builtInDetectorElementType, nil)
	null, unknown := types.SetNull(builtInDetectorElementType), types.SetUnknown(builtInDetectorElementType)
	for _, tc := range []struct {
		name           string
		next, previous types.Set
		changed        bool
		sent           types.Set
	}{
		{"left out keeps what the store has", null, email, false, email},
		{"unknown keeps what the store has", unknown, email, false, email},
		{"the same selection is no change", email, email, false, email},
		{"another selection replaces it", ssn, email, true, ssn},
		{"an empty list clears it", none, email, true, none},
		{"an empty list for a store with none is no change", none, none, false, none},
		{"an empty list for a store that has no set is no change", none, null, false, none},
		{"a first selection is a change", email, none, true, email},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.changed, detectorSelectionsChanged(tc.next, tc.previous))
			require.True(t, tc.sent.Equal(selectedDetectors(tc.next, tc.previous)))
		})
	}
}

// A part of the exclusions that is configured in part takes the rest from the store, a set included.
func TestKeepNestedStateFillsDetectorsFromTheStore(t *testing.T) {
	ctx := context.Background()
	email := builtInDetectorSet(t, BuiltInDetectorModel{ID: types.StringValue("email"), Enabled: types.BoolValue(true)})
	stored := exclusionsObject(types.BoolValue(true), semanticObject(types.BoolValue(true), types.StringValue("old")),
		builtInDetectorsObject(types.BoolValue(true), email), customDetectorsObject(types.BoolValue(true), types.SetValueMust(customDetectorElementType, nil)))
	// The semantic prompt is changed, and everything else is left out of the configuration.
	planned := exclusionsObject(types.BoolUnknown(), semanticObject(types.BoolUnknown(), types.StringValue("new")),
		types.ObjectUnknown(builtInDetectorsAttrTypes), customDetectorsObject(types.BoolUnknown(), types.SetUnknown(customDetectorElementType)))
	want := exclusionsObject(types.BoolValue(true), semanticObject(types.BoolValue(true), types.StringValue("new")),
		builtInDetectorsObject(types.BoolValue(true), email), customDetectorsObject(types.BoolValue(true), types.SetValueMust(customDetectorElementType, nil)))
	// What the configuration says: the prompt, and nothing else.
	configured := exclusionsObject(types.BoolNull(), semanticObject(types.BoolNull(), types.StringValue("new")),
		types.ObjectNull(builtInDetectorsAttrTypes), types.ObjectNull(customDetectorsAttrTypes))
	stateExists := tfsdk.State{Raw: tftypes.NewValue(tftypes.Object{AttributeTypes: map[string]tftypes.Type{}}, map[string]tftypes.Value{})}
	req := planmodifier.ObjectRequest{State: stateExists, ConfigValue: configured, PlanValue: planned, StateValue: stored}
	resp := planmodifier.ObjectResponse{PlanValue: planned}
	keepNested().PlanModifyObject(ctx, req, &resp)
	require.True(t, want.Equal(resp.PlanValue), "got %s", resp.PlanValue)
}

// A detector list that comes from another resource's output is not known during planning. The apply may
// resolve it to another selection than the stored one, so the plan must not keep the stored selection.
func TestKeepNestedStateLeavesAnUnknownDetectorListToTheApply(t *testing.T) {
	ctx := context.Background()
	email := builtInDetectorSet(t, BuiltInDetectorModel{ID: types.StringValue("email"), Enabled: types.BoolValue(true)})
	none := types.SetValueMust(customDetectorElementType, nil)
	stored := exclusionsObject(types.BoolValue(true), semanticObject(types.BoolValue(true), types.StringValue("p")),
		builtInDetectorsObject(types.BoolValue(true), email), customDetectorsObject(types.BoolValue(true), none))
	// The built-in detector list is the only setting that the configuration sets, to a value that is not known yet.
	configured := exclusionsObject(types.BoolNull(), types.ObjectNull(semanticAttrTypes),
		builtInDetectorsObject(types.BoolNull(), types.SetUnknown(builtInDetectorElementType)), types.ObjectNull(customDetectorsAttrTypes))
	planned := exclusionsObject(types.BoolUnknown(), types.ObjectUnknown(semanticAttrTypes),
		builtInDetectorsObject(types.BoolUnknown(), types.SetUnknown(builtInDetectorElementType)), types.ObjectUnknown(customDetectorsAttrTypes))
	want := exclusionsObject(types.BoolValue(true), semanticObject(types.BoolValue(true), types.StringValue("p")),
		builtInDetectorsObject(types.BoolValue(true), types.SetUnknown(builtInDetectorElementType)), customDetectorsObject(types.BoolValue(true), none))
	stateExists := tfsdk.State{Raw: tftypes.NewValue(tftypes.Object{AttributeTypes: map[string]tftypes.Type{}}, map[string]tftypes.Value{})}
	req := planmodifier.ObjectRequest{State: stateExists, ConfigValue: configured, PlanValue: planned, StateValue: stored}
	resp := planmodifier.ObjectResponse{PlanValue: planned}
	keepNested().PlanModifyObject(ctx, req, &resp)
	require.True(t, want.Equal(resp.PlanValue), "got %s", resp.PlanValue)
}
