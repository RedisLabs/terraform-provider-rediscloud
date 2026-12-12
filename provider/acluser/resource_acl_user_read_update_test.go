package acluser_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/acluser"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
)

func newTestAclUser(t *testing.T, fake *testhelpers.FakeAPI) (resource.Resource, schema.Schema) {
	t.Helper()
	r := acluser.NewAclUserResource()
	var configured resource.ConfigureResponse
	r.(resource.ResourceWithConfigure).Configure(t.Context(), resource.ConfigureRequest{ProviderData: testhelpers.NewAPIClient(t, fake)}, &configured)
	require.Empty(t, configured.Diagnostics)
	var response resource.SchemaResponse
	r.Schema(t.Context(), resource.SchemaRequest{}, &response)
	require.Empty(t, response.Diagnostics)
	return r, response.Schema
}

func testAclUserState(t *testing.T, s schema.Schema, password types.String) (acluser.AclUserResourceModel, tfsdk.State) {
	t.Helper()
	prior := acluser.AclUserResourceModel{
		ID: types.StringValue("42"), Name: types.StringValue("test-user"), Role: types.StringValue("reader"),
		Password: password,
		Timeouts: timeouts.Value{Object: types.ObjectValueMust(s.Blocks["timeouts"].Type().(timeouts.Type).AttrTypes, map[string]attr.Value{
			"create": types.StringNull(), "read": types.StringValue("2s"), "update": types.StringValue("17s"), "delete": types.StringNull(),
		})},
	}
	state := tfsdk.State{Schema: s}
	require.Empty(t, state.Set(t.Context(), &prior))
	return prior, state
}

func TestAclUserReadAfterNotFound(t *testing.T) {
	for _, scenario := range []string{"reappears", "stays absent", "permission denied"} {
		t.Run(scenario, func(t *testing.T) {
			fake := testhelpers.NewFakeAPI()
			gets := 0
			fake.Handle("GET /acl/users/42", func(*http.Request) (any, error) {
				gets++
				switch scenario {
				case "permission denied":
					return nil, testhelpers.StatusError{Code: http.StatusForbidden}
				case "reappears":
					if gets > 1 {
						return json.RawMessage(`{"id":42,"status":"active","name":"test-user","role":"writer"}`), nil
					}
				}
				return nil, testhelpers.NotFound()
			})
			r, s := newTestAclUser(t, fake)
			before, prior := testAclUserState(t, s, types.StringValue("synthetic-test-value"))
			response := resource.ReadResponse{State: prior}
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				r.Read(t.Context(), resource.ReadRequest{State: prior}, &response)
				require.LessOrEqual(t, time.Since(start), 2*time.Second)
			})
			switch scenario {
			case "reappears":
				require.Empty(t, response.Diagnostics)
				require.Equal(t, 2, gets)
				before.Role = types.StringValue("writer")
			case "stays absent":
				require.Len(t, response.Diagnostics.Errors(), 1)
				require.Contains(t, response.Diagnostics.Errors()[0].Detail(), "42")
				require.Greater(t, gets, 1)
			case "permission denied":
				require.Len(t, response.Diagnostics.Errors(), 1)
				require.Contains(t, response.Diagnostics.Errors()[0].Detail(), "403")
				require.Equal(t, 1, gets)
			}
			expectAclUserState(t, response.State, before)
		})
	}
}

func TestAclUserUpdateState(t *testing.T) {
	const password = "synthetic-test-value"
	forbidden := testhelpers.StatusError{Code: http.StatusForbidden}
	for _, tc := range []struct {
		name          string
		priorPassword types.String
		newPassword   string
		role          string
		wantPUT       bool
		rejectPUT     bool
		failedRead    int
		wantGETs      int
	}{
		{name: "role edit", priorPassword: types.StringValue(password), role: "writer", wantPUT: true, wantGETs: 2},
		{name: "imported password ignored", priorPassword: types.StringNull(), role: "writer", wantPUT: true, wantGETs: 2},
		{name: "password-only request omits role", priorPassword: types.StringValue(password), newPassword: "new-synthetic-value", role: "reader", wantPUT: true, wantGETs: 2},
		{name: "both updated values survive readiness error", priorPassword: types.StringValue(password), newPassword: "new-synthetic-value", role: "writer", wantPUT: true, failedRead: 1, wantGETs: 1},
		{name: "timeout only", priorPassword: types.StringValue(password), role: "reader"},
		{name: "rejected write keeps prior values", priorPassword: types.StringValue(password), role: "writer", wantPUT: true, rejectPUT: true},
		{name: "failed second readiness keeps accepted values", priorPassword: types.StringValue(password), role: "writer", wantPUT: true, failedRead: 2, wantGETs: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := testhelpers.NewFakeAPI()
			gets, puts := 0, 0
			var payload map[string]string
			fake.Handle("PUT /acl/users/42", func(req *http.Request) (any, error) {
				puts++
				if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
					return nil, err
				}
				if tc.rejectPUT {
					return nil, forbidden
				}
				return fake.RegisterTask("updateUser", 42), nil
			})
			fake.Handle("GET /acl/users/42", func(*http.Request) (any, error) {
				gets++
				if gets == tc.failedRead {
					return nil, forbidden
				}
				return json.RawMessage(`{"id":42,"status":"active","name":"stale","role":"reader"}`), nil
			})
			r, s := newTestAclUser(t, fake)
			before, prior := testAclUserState(t, s, tc.priorPassword)
			planned := before
			planned.ID = types.StringUnknown()
			planned.Role = types.StringValue(tc.role)
			if tc.newPassword != "" {
				planned.Password = types.StringValue(tc.newPassword)
			}
			planned.Timeouts.Object = types.ObjectNull(before.Timeouts.AttributeTypes(t.Context()))
			plan := tfsdk.Plan{Schema: s}
			require.Empty(t, plan.Set(t.Context(), &planned))
			response := resource.UpdateResponse{State: prior}
			synctest.Test(t, func(t *testing.T) {
				r.Update(t.Context(), resource.UpdateRequest{State: prior, Plan: plan}, &response)
			})
			require.Equal(t, tc.wantGETs, gets)
			if tc.wantPUT {
				require.Equal(t, 1, puts)
				sentPassword, ok := payload["password"]
				require.True(t, ok && sentPassword == tc.newPassword, "incorrect password field in update")
				if planned.Role.Equal(before.Role) {
					require.Len(t, payload, 1)
				} else {
					require.Equal(t, tc.role, payload["role"])
					require.Len(t, payload, 2)
				}
			} else {
				require.Zero(t, puts)
			}
			want := planned
			want.ID = before.ID
			switch {
			case tc.rejectPUT:
				want = before
				require.Len(t, response.Diagnostics.Errors(), 1)
				require.Equal(t, "Failed to update ACL user", response.Diagnostics.Errors()[0].Summary())
			case tc.failedRead > 0:
				require.Len(t, response.Diagnostics.Errors(), 1)
				require.Equal(t, "ACL user failed to become active", response.Diagnostics.Errors()[0].Summary())
			default:
				require.Empty(t, response.Diagnostics)
			}
			expectAclUserState(t, response.State, want)
		})
	}
}

func expectAclUserState(t *testing.T, state tfsdk.State, want acluser.AclUserResourceModel) {
	t.Helper()
	require.False(t, state.Raw.IsNull(), "the provider lost the managed ACL user")
	var got acluser.AclUserResourceModel
	require.Empty(t, state.Get(t.Context(), &got))
	require.Equal(t, want.ID, got.ID)
	require.Equal(t, want.Name, got.Name)
	require.Equal(t, want.Role, got.Role)
	require.Equal(t, want.Timeouts, got.Timeouts)
	require.True(t, got.Password.Equal(want.Password), "the stored password changed unexpectedly")
}
