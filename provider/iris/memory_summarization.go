package iris

import (
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/customtypes"
)

// EventCountModel is the event-count trigger inside the summarization attribute.
type EventCountModel struct {
	Threshold   types.Int64 `tfsdk:"threshold"`
	RetainCount types.Int64 `tfsdk:"retain_count"`
}

// SummarizationModel is the summarization attribute. Iris stores these settings as one object.
type SummarizationModel struct {
	Enabled         types.Bool   `tfsdk:"enabled"`
	TriggerStrategy types.String `tfsdk:"trigger_strategy"`
	EventCount      types.Object `tfsdk:"event_count"`
}

var (
	eventCountAttrTypes    = customtypes.AttrTypesOf(EventCountModel{})
	summarizationAttrTypes = customtypes.AttrTypesOf(SummarizationModel{EventCount: types.ObjectNull(eventCountAttrTypes)})
)

// summarizationValues are the settings of the summarization attribute without its nesting, so the
// patch and the validators can compare them one by one. A setting in an attribute that is null is
// null, and one in an attribute that is unknown is unknown.
type summarizationValues struct {
	Enabled         types.Bool
	TriggerStrategy types.String
	Threshold       types.Int64
	RetainCount     types.Int64
}

// summarizationValuesOf flattens a summarization attribute.
func summarizationValuesOf(value types.Object) summarizationValues {
	result := summarizationValues{Enabled: types.BoolNull(), TriggerStrategy: types.StringNull(), Threshold: types.Int64Null(), RetainCount: types.Int64Null()}
	if value.IsUnknown() {
		return summarizationValues{Enabled: types.BoolUnknown(), TriggerStrategy: types.StringUnknown(), Threshold: types.Int64Unknown(), RetainCount: types.Int64Unknown()}
	}
	if value.IsNull() {
		return result
	}
	attributes := value.Attributes()
	if enabled, ok := attributes["enabled"].(types.Bool); ok {
		result.Enabled = enabled
	}
	if strategy, ok := attributes["trigger_strategy"].(types.String); ok {
		result.TriggerStrategy = strategy
	}
	if event, ok := attributes["event_count"].(types.Object); ok {
		if event.IsUnknown() {
			result.Threshold, result.RetainCount = types.Int64Unknown(), types.Int64Unknown()
		} else if !event.IsNull() {
			if threshold, ok := event.Attributes()["threshold"].(types.Int64); ok {
				result.Threshold = threshold
			}
			if retain, ok := event.Attributes()["retain_count"].(types.Int64); ok {
				result.RetainCount = retain
			}
		}
	}
	return result
}

// summarizationFromAPI is what Iris reports: null when the store has no summarization settings, and a
// null event_count when it has no event-count trigger.
func summarizationFromAPI(summarization *memorySummarization) types.Object {
	if summarization == nil {
		return types.ObjectNull(summarizationAttrTypes)
	}
	event := types.ObjectNull(eventCountAttrTypes)
	if summarization.EventCount != nil {
		event = types.ObjectValueMust(eventCountAttrTypes, map[string]attr.Value{
			"threshold":    types.Int64PointerValue(summarization.EventCount.Threshold),
			"retain_count": types.Int64PointerValue(summarization.EventCount.RetainCount),
		})
	}
	return types.ObjectValueMust(summarizationAttrTypes, map[string]attr.Value{
		"enabled":          types.BoolPointerValue(summarization.Enabled),
		"trigger_strategy": types.StringPointerValue(summarization.TriggerStrategy),
		"event_count":      event,
	})
}
