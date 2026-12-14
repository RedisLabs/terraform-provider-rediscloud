package iris

import (
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/customtypes"
)

// OwnershipModel is the ownership attribute. Iris reports the mode that was set together with the
// policy that follows from it: INHERIT resolves to the tenant or global default, and an explicit
// mode resolves to the store itself.
type OwnershipModel struct {
	Mode    types.String `tfsdk:"mode"`
	Enabled types.Bool   `tfsdk:"enabled"`
	Source  types.String `tfsdk:"source"`
}

var ownershipAttrTypes = customtypes.AttrTypesOf(OwnershipModel{})

// ownershipModeOf is the mode of an ownership attribute: null when the attribute is null, and unknown
// when it is unknown.
func ownershipModeOf(value types.Object) types.String {
	if value.IsUnknown() {
		return types.StringUnknown()
	}
	if value.IsNull() {
		return types.StringNull()
	}
	if mode, ok := value.Attributes()["mode"].(types.String); ok {
		return mode
	}
	return types.StringNull()
}

// ownershipFromAPI is what Iris reports: null when the store has no ownership settings.
func ownershipFromAPI(ownership *memoryOwnership) types.Object {
	if ownership == nil {
		return types.ObjectNull(ownershipAttrTypes)
	}
	return types.ObjectValueMust(ownershipAttrTypes, map[string]attr.Value{
		"mode":    types.StringPointerValue(ownership.Mode),
		"enabled": types.BoolPointerValue(ownership.Enabled),
		"source":  types.StringPointerValue(ownership.Source),
	})
}
