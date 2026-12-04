package iris

import (
	"context"
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

// Replacing a memory type under its own name deletes it and then cannot create it
// again, because Iris never reuses a removed name. The status alone does not tell
// a user that, so only a conflict gets the explanation.
func TestMemoryTypeCreateExplainsAConflict(t *testing.T) {
	for _, tc := range []struct {
		status  int
		explain bool
	}{
		{http.StatusConflict, true},
		{http.StatusBadRequest, false},
		{http.StatusForbidden, false},
	} {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			r := testResource(t, "iris_agent_memory_type", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(`{"type":"https://errors.example.com/conflict"}`))
			})
			config, plan := objects(t, r, map[string]attr.Value{"store_id": types.StringValue("store-1"), "name": types.StringValue("preference")})
			ctx := context.Background()
			resp := resource.CreateResponse{State: tfsdk.State{Schema: config.Schema, Raw: tftypes.NewValue(config.Schema.Type().TerraformType(ctx), nil)}}
			r.Create(ctx, resource.CreateRequest{Config: config, Plan: plan}, &resp)

			require.True(t, resp.Diagnostics.HasError())
			detail := resp.Diagnostics.Errors()[0].Detail()
			require.Contains(t, detail, http.StatusText(tc.status))
			if tc.explain {
				require.Contains(t, detail, "retired")
				require.Contains(t, detail, "-replace")
				require.Contains(t, detail, "Use a different name")
			} else {
				require.NotContains(t, detail, "retired")
			}
		})
	}
}
