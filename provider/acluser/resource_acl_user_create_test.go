package acluser_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"testing/synctest"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/acluser"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
)

func TestAclUserCreateState(t *testing.T) {
	const password = "synthetic-test-value"
	active := map[string]any{"id": 42, "status": "active", "name": "stale-name", "role": "stale-role"}

	rejected := testhelpers.StatusError{Code: http.StatusBadRequest, Body: map[string]string{"description": "request rejected"}}

	for _, tc := range []struct {
		name       string
		postError  error
		reads      []any
		diagnostic string
	}{
		{name: "rejected create", postError: rejected, diagnostic: "Failed to create ACL user"},
		{name: "readiness check fails", reads: []any{rejected}, diagnostic: "ACL user failed to become active"},
		{name: "user absent during second readiness check", reads: []any{active, testhelpers.NotFound()}, diagnostic: "ACL user failed to become active"},
		{name: "active checks return stale attributes", reads: []any{active, active}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := testhelpers.NewFakeAPI()
			creates, reads := 0, 0
			var payload map[string]string
			fake.Handle("POST /acl/users", func(req *http.Request) (any, error) {
				creates++
				if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
					return nil, err
				}
				if tc.postError != nil {
					return nil, tc.postError
				}
				return fake.RegisterTask("createUser", 42), nil
			})
			fake.Handle("GET /acl/users/42", func(*http.Request) (any, error) {
				reads++
				if reads > len(tc.reads) {
					return nil, fmt.Errorf("unexpected user read %d", reads)
				}
				result := tc.reads[reads-1]
				if err, ok := result.(error); ok {
					return nil, err
				}
				return result, nil
			})

			ctx := t.Context()
			r, s := newTestAclUser(t, fake)
			plan := tfsdk.Plan{Schema: s}
			model := acluser.AclUserResourceModel{
				ID:       types.StringUnknown(),
				Name:     types.StringValue("test-user"),
				Role:     types.StringValue("test-role"),
				Password: types.StringValue(password),
				Timeouts: timeouts.Value{Object: types.ObjectNull(s.Blocks["timeouts"].Type().(timeouts.Type).AttrTypes)},
			}
			require.Empty(t, plan.Set(ctx, &model))
			response := resource.CreateResponse{State: tfsdk.State{Schema: s}}
			// Advance the two active checks and their 15-second settling delay on the test clock.
			synctest.Test(t, func(t *testing.T) {
				r.Create(t.Context(), resource.CreateRequest{Plan: plan}, &response)
			})

			require.Equal(t, 1, creates)
			require.True(t, payload["password"] == password, "create payload must preserve the configured password")
			require.Equal(t, model.Name.ValueString(), payload["name"])
			require.Equal(t, model.Role.ValueString(), payload["role"])
			require.Equal(t, len(tc.reads), reads)
			if tc.diagnostic == "" {
				require.Empty(t, response.Diagnostics)
			} else {
				require.Len(t, response.Diagnostics.Errors(), 1)
				require.Equal(t, tc.diagnostic, response.Diagnostics.Errors()[0].Summary())
			}
			if tc.postError != nil {
				require.True(t, response.State.Raw.IsNull())
				return
			}
			model.ID = types.StringValue("42")
			expectAclUserState(t, response.State, model)
		})
	}
}
