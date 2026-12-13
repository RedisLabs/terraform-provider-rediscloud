package customtypes_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/attr/xattr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/customtypes"
)

func TestDatabaseSetsPreserveTerraformValues(t *testing.T) {
	ctx := t.Context()
	for _, typ := range []interface {
		basetypes.SetTypable
		ElementType() attr.Type
	}{
		customtypes.NewDatabaseAlertSetType(),
		customtypes.NewDatabaseModuleSetType(),
	} {
		t.Run(typ.String(), func(t *testing.T) {
			elementType := typ.ElementType()
			assert.False(t, typ.Equal(types.SetType{ElemType: elementType}))
			for _, raw := range []types.Set{
				types.SetNull(elementType),
				types.SetUnknown(elementType),
				types.SetValueMust(elementType, nil),
			} {
				value, diags := typ.ValueFromSet(ctx, raw)
				require.False(t, diags.HasError())
				assert.True(t, typ.Equal(value.Type(ctx)))
				wire, err := value.ToTerraformValue(ctx)
				require.NoError(t, err)
				expected, err := raw.ToTerraformValue(ctx)
				require.NoError(t, err)
				assert.True(t, expected.Equal(wire))
				restored, err := typ.ValueFromTerraform(ctx, wire)
				require.NoError(t, err)
				assert.True(t, value.Equal(restored))
			}
		})
	}
}

func TestDatabaseModuleSetValidateAttribute(t *testing.T) {
	elementType := customtypes.NewDatabaseModuleSetType().ElementType().(types.ObjectType)
	module := func(name types.String) types.Object {
		return types.ObjectValueMust(elementType.AttrTypes, map[string]attr.Value{"name": name})
	}
	for _, tc := range []struct {
		name      string
		value     types.Object
		wantError bool
	}{
		{"valid", module(types.StringValue("RedisJSON")), false},
		{"deferred name", module(types.StringUnknown()), false},
		{"deferred module", types.ObjectUnknown(elementType.AttrTypes), false},
		{"empty name", module(types.StringValue("")), true},
		{"null name", module(types.StringNull()), true},
		{"null module", types.ObjectNull(elementType.AttrTypes), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			modules := customtypes.DatabaseModuleSetValue{SetValue: types.SetValueMust(elementType, []attr.Value{tc.value})}
			var resp xattr.ValidateAttributeResponse
			modules.ValidateAttribute(t.Context(), xattr.ValidateAttributeRequest{Path: path.Root("modules")}, &resp)
			assert.Equal(t, tc.wantError, resp.Diagnostics.HasError())
		})
	}
}
