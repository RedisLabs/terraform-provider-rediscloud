package iris

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/customtypes"
)

// SemanticExclusionsModel is the semantic part of the exclusions attribute.
type SemanticExclusionsModel struct {
	Enabled types.Bool   `tfsdk:"enabled"`
	Prompt  types.String `tfsdk:"prompt"`
}

// BuiltInDetectorsModel is the built-in detector group of the exclusions attribute.
type BuiltInDetectorsModel struct {
	Enabled   types.Bool `tfsdk:"enabled"`
	Detectors types.Set  `tfsdk:"detectors"`
}

// CustomDetectorsModel is the custom detector group of the exclusions attribute.
type CustomDetectorsModel struct {
	Enabled   types.Bool `tfsdk:"enabled"`
	Detectors types.Set  `tfsdk:"detectors"`
}

// ExclusionsModel is the exclusions attribute. Iris stores the sensitive-data exclusions as one object.
type ExclusionsModel struct {
	Enabled          types.Bool   `tfsdk:"enabled"`
	Semantic         types.Object `tfsdk:"semantic"`
	BuiltInDetectors types.Object `tfsdk:"built_in_detectors"`
	CustomDetectors  types.Object `tfsdk:"custom_detectors"`
}

var (
	semanticAttrTypes         = customtypes.AttrTypesOf(SemanticExclusionsModel{})
	builtInDetectorsAttrTypes = customtypes.AttrTypesOf(BuiltInDetectorsModel{Detectors: types.SetNull(builtInDetectorElementType)})
	customDetectorsAttrTypes  = customtypes.AttrTypesOf(CustomDetectorsModel{Detectors: types.SetNull(customDetectorElementType)})
	exclusionsAttrTypes       = customtypes.AttrTypesOf(ExclusionsModel{
		Semantic:         types.ObjectNull(semanticAttrTypes),
		BuiltInDetectors: types.ObjectNull(builtInDetectorsAttrTypes),
		CustomDetectors:  types.ObjectNull(customDetectorsAttrTypes),
	})
)

// exclusionsValues are the settings of the exclusions attribute without its nesting, so the patch and
// the validators can compare them one by one. A setting in an attribute that is null is null, and one
// in an attribute that is unknown is unknown. The detector sets are the detectors of each group.
type exclusionsValues struct {
	Enabled         types.Bool
	SemanticEnabled types.Bool
	SemanticPrompt  types.String
	BuiltInEnabled  types.Bool
	BuiltIn         types.Set
	CustomEnabled   types.Bool
	Custom          types.Set
}

// exclusionsValuesOf flattens an exclusions attribute.
func exclusionsValuesOf(value types.Object) exclusionsValues {
	if value.IsUnknown() {
		return exclusionsValues{Enabled: types.BoolUnknown(), SemanticEnabled: types.BoolUnknown(), SemanticPrompt: types.StringUnknown(),
			BuiltInEnabled: types.BoolUnknown(), BuiltIn: types.SetUnknown(builtInDetectorElementType),
			CustomEnabled: types.BoolUnknown(), Custom: types.SetUnknown(customDetectorElementType)}
	}
	result := exclusionsValues{Enabled: types.BoolNull(), SemanticEnabled: types.BoolNull(), SemanticPrompt: types.StringNull(),
		BuiltInEnabled: types.BoolNull(), BuiltIn: types.SetNull(builtInDetectorElementType),
		CustomEnabled: types.BoolNull(), Custom: types.SetNull(customDetectorElementType)}
	if value.IsNull() {
		return result
	}
	attributes := value.Attributes()
	if enabled, ok := attributes["enabled"].(types.Bool); ok {
		result.Enabled = enabled
	}
	if semantic, ok := attributes["semantic"].(types.Object); ok {
		switch {
		case semantic.IsUnknown():
			result.SemanticEnabled, result.SemanticPrompt = types.BoolUnknown(), types.StringUnknown()
		case !semantic.IsNull():
			if enabled, ok := semantic.Attributes()["enabled"].(types.Bool); ok {
				result.SemanticEnabled = enabled
			}
			if prompt, ok := semantic.Attributes()["prompt"].(types.String); ok {
				result.SemanticPrompt = prompt
			}
		}
	}
	result.BuiltInEnabled, result.BuiltIn = detectorGroupOf(attributes["built_in_detectors"], types.SetNull(builtInDetectorElementType), types.SetUnknown(builtInDetectorElementType))
	result.CustomEnabled, result.Custom = detectorGroupOf(attributes["custom_detectors"], types.SetNull(customDetectorElementType), types.SetUnknown(customDetectorElementType))
	return result
}

// detectorGroupOf reads the enabled flag and the detectors of a detector group, which is null or unknown
// as a whole when it is.
func detectorGroupOf(group attr.Value, null, unknown types.Set) (types.Bool, types.Set) {
	object, ok := group.(types.Object)
	switch {
	case !ok || object.IsNull():
		return types.BoolNull(), null
	case object.IsUnknown():
		return types.BoolUnknown(), unknown
	}
	enabled, detectors := types.BoolNull(), null
	if value, ok := object.Attributes()["enabled"].(types.Bool); ok {
		enabled = value
	}
	if value, ok := object.Attributes()["detectors"].(types.Set); ok {
		detectors = value
	}
	return enabled, detectors
}

// exclusionsFromAPI is what Iris reports: null when the store has no exclusions, and a null part for each
// part of the exclusions that it does not have.
func exclusionsFromAPI(ctx context.Context, exclusions *memoryExclusions) (types.Object, diag.Diagnostics) {
	if exclusions == nil {
		return types.ObjectNull(exclusionsAttrTypes), nil
	}
	var diagnostics diag.Diagnostics
	semantic := types.ObjectNull(semanticAttrTypes)
	if exclusions.Semantic != nil {
		semantic = types.ObjectValueMust(semanticAttrTypes, map[string]attr.Value{
			"enabled": types.BoolPointerValue(exclusions.Semantic.Enabled),
			"prompt":  types.StringPointerValue(exclusions.Semantic.Prompt),
		})
	}
	builtIn := types.ObjectNull(builtInDetectorsAttrTypes)
	if exclusions.BuiltInDetectors != nil {
		models := make([]BuiltInDetectorModel, 0, len(exclusions.BuiltInDetectors.Detectors))
		for _, v := range exclusions.BuiltInDetectors.Detectors {
			models = append(models, BuiltInDetectorModel{ID: types.StringValue(v.ID), Enabled: types.BoolValue(v.Enabled), Action: types.StringPointerValue(v.Action)})
		}
		detectors, d := types.SetValueFrom(ctx, builtInDetectorElementType, models)
		diagnostics.Append(d...)
		builtIn = types.ObjectValueMust(builtInDetectorsAttrTypes, map[string]attr.Value{"enabled": types.BoolPointerValue(exclusions.BuiltInDetectors.Enabled), "detectors": detectors})
	}
	custom := types.ObjectNull(customDetectorsAttrTypes)
	if exclusions.CustomDetectors != nil {
		models := make([]CustomDetectorModel, 0, len(exclusions.CustomDetectors.Detectors))
		for _, v := range exclusions.CustomDetectors.Detectors {
			models = append(models, CustomDetectorModel{Name: types.StringValue(v.Name), Enabled: types.BoolValue(v.Enabled), Action: types.StringPointerValue(v.Action), Pattern: types.StringValue(v.Matcher.Regex.Pattern)})
		}
		detectors, d := types.SetValueFrom(ctx, customDetectorElementType, models)
		diagnostics.Append(d...)
		custom = types.ObjectValueMust(customDetectorsAttrTypes, map[string]attr.Value{"enabled": types.BoolPointerValue(exclusions.CustomDetectors.Enabled), "detectors": detectors})
	}
	return types.ObjectValueMust(exclusionsAttrTypes, map[string]attr.Value{
		"enabled":            types.BoolPointerValue(exclusions.Enabled),
		"semantic":           semantic,
		"built_in_detectors": builtIn,
		"custom_detectors":   custom,
	}), diagnostics
}
