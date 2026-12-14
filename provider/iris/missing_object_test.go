package iris

import (
	"context"
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

// irisNotFound answers as Iris does for an object it does not have: a 404 that
// carries the shared resource-not-found problem.
func irisNotFound(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write([]byte(`{"type":"/errors/resource-not-found","title":"Not Found","status":404}`))
}

// An object that Iris says it no longer has is dropped from state, and the warning
// says why the next plan wants a new one. Any other failure to read it must stay an
// error, otherwise a denied, misrouted or broken read would silently forget a live
// object and the next apply would create a second one.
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
		for _, response := range []struct {
			name    string
			answer  func(http.ResponseWriter)
			removed bool   // whether the object is dropped from state, with a warning rather than an error
			detail  string // text the single diagnostic's detail must contain
		}{
			{"Iris 404", irisNotFound, true, "removed it from state"},
			{"gateway 404", func(w http.ResponseWriter) { http.Error(w, "404 page not found", http.StatusNotFound) }, false, "Iris API returned HTTP 404 (Not Found)"},
			{"403", func(w http.ResponseWriter) {
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"title":"unavailable"}`))
			}, false, "Iris API returned HTTP 403 (Forbidden)"},
		} {
			t.Run(tc.name+"/"+response.name, func(t *testing.T) {
				r := testResource(t, tc.resource, func(w http.ResponseWriter, _ *http.Request) { response.answer(w) })
				config, _ := objects(t, r, tc.values)
				resp := resource.ReadResponse{State: tfsdk.State(config)}
				r.Read(context.Background(), resource.ReadRequest{State: tfsdk.State(config)}, &resp)

				require.Len(t, resp.Diagnostics, 1, resp.Diagnostics)
				diagnostic := resp.Diagnostics[0]
				require.Contains(t, diagnostic.Detail(), response.detail)
				if response.removed {
					// The warning names the object, so its summary and detail are per resource.
					require.Equal(t, diag.SeverityWarning, diagnostic.Severity())
					require.Equal(t, tc.summary, diagnostic.Summary())
					require.Contains(t, diagnostic.Detail(), tc.mentions)
					require.True(t, resp.State.Raw.IsNull(), "a missing object must leave state")
					return
				}
				require.Equal(t, diag.SeverityError, diagnostic.Severity())
				require.Equal(t, "Failed to read Iris resource", diagnostic.Summary())
				require.False(t, resp.State.Raw.IsNull(), "a failed read must keep state")
			})
		}
	}
}
