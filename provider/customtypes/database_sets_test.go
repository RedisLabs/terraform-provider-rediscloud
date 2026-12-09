package customtypes_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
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
