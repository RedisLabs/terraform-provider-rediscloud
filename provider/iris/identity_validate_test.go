package iris

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestIdentityKeyNeedsAGrantWhileItsConfigurationIsChecked(t *testing.T) {
	ctx := context.Background()
	r := NewIdentityAPIKeyResource().(*identityAPIKeyResource)
	actions := types.SetValueMust(types.StringType, []attr.Value{types.StringValue("read")})
	one, d := types.SetValueFrom(ctx, grantElementType, []IdentityGrantModel{{Product: types.StringValue("memory"), ResourceType: types.StringValue("mem-store"), ResourceID: types.StringValue("store-1"), Actions: actions}})
	require.False(t, d.HasError(), d)
	for _, tc := range []struct {
		name     string
		grants   types.Set
		rejected bool
	}{
		// Terraform gives a validator a null set when there is no grant block, or a dynamic block has nothing to iterate over.
		{"no grant block", types.SetNull(grantElementType), true},
		{"an empty set", types.SetValueMust(grantElementType, nil), true},
		// Something that is created in the same apply is only known then, and Create checks it.
		{"grants that are not known yet", types.SetUnknown(grantElementType), false},
		{"one grant", one, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config, _ := objects(t, r, map[string]attr.Value{"grant": tc.grants})
			resp := resource.ValidateConfigResponse{}
			r.ValidateConfig(ctx, resource.ValidateConfigRequest{Config: config}, &resp)
			require.Equal(t, tc.rejected, resp.Diagnostics.HasError(), resp.Diagnostics)
			if tc.rejected {
				require.Equal(t, "Missing API key grants", resp.Diagnostics.Errors()[0].Summary())
			}
		})
	}
}
