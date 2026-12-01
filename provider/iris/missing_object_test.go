package iris

import (
	"context"
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

// An object that Iris no longer has is dropped from state, and the warning says
// why the next plan wants a new one. Any other failure to read it must stay an
// error, otherwise a denied or broken read would silently forget a live object.
func TestReadWarnsWhenIrisNoLongerHasTheObject(t *testing.T) {
	for _, tc := range []struct {
		name, resource, summary, mentions string
		values                            map[string]attr.Value
	}{
		{"store", "iris_agent_memory", "Iris memory store not found", "store-1",
			map[string]attr.Value{"id": types.StringValue("store-1")}},
		{"memory type", "iris_agent_memory_type", "Iris memory type not found", "preference",
			map[string]attr.Value{"id": types.StringValue("store-1/preference"), "store_id": types.StringValue("store-1"), "name": types.StringValue("preference")}},
		{"key", "iris_identity_api_key", "Iris API key not found", "key-1",
			map[string]attr.Value{"id": types.StringValue("key-1")}},
	} {
		for _, status := range []int{http.StatusNotFound, http.StatusForbidden} {
			t.Run(tc.name+"/"+http.StatusText(status), func(t *testing.T) {
				r := testResource(t, tc.resource, func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Content-Type", "application/problem+json")
					w.WriteHeader(status)
					_, _ = w.Write([]byte(`{"title":"unavailable"}`))
				})
				config, _ := objects(t, r, tc.values)
				resp := resource.ReadResponse{State: tfsdk.State(config)}
				r.Read(context.Background(), resource.ReadRequest{State: tfsdk.State(config)}, &resp)

				if status == http.StatusNotFound {
					require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
					require.Equal(t, 1, resp.Diagnostics.WarningsCount(), resp.Diagnostics)
					warning := resp.Diagnostics.Warnings()[0]
					require.Equal(t, tc.summary, warning.Summary())
					require.Contains(t, warning.Detail(), tc.mentions)
					require.Contains(t, warning.Detail(), "removed it from state")
					require.True(t, resp.State.Raw.IsNull(), "a missing object must leave state")
					return
				}
				require.True(t, resp.Diagnostics.HasError())
				require.Zero(t, resp.Diagnostics.WarningsCount(), resp.Diagnostics)
				require.False(t, resp.State.Raw.IsNull(), "a failed read must keep state")
			})
		}
	}
}
