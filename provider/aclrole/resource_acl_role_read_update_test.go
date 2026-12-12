package aclrole_test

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
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/aclrole"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
)

func TestAclRoleReadAfterMissingListEntry(t *testing.T) {
	missing := json.RawMessage(`{"roles":[{"id":77,"name":"another-role"}]}`)
	reappeared := json.RawMessage(`{"roles":[{"id":42,"name":"renamed","redisRules":[{
		"ruleName":"Read-Only","databases":[{"subscriptionId":10,"databaseId":30},
		{"subscriptionId":11,"databaseId":40,"regions":["us-east-1"]},{"subscriptionId":10,"databaseId":20}]
	}]}]}`)
	forbidden := testhelpers.StatusError{Code: http.StatusForbidden}
	for _, tc := range []struct {
		name      string
		last      any
		omitFirst bool
		wantError string
	}{
		{name: "temporary omission then renamed role", omitFirst: true, last: reappeared},
		{name: "persistent omission retains role", last: missing, wantError: "42"},
		{name: "forbidden retains role immediately", last: forbidden, wantError: "403"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				fake := testhelpers.NewFakeAPI()
				gets := 0
				fake.Handle("GET /acl/roles", func(*http.Request) (any, error) {
					gets++
					if gets == 1 && tc.omitFirst {
						return missing, nil
					}
					if err, ok := tc.last.(error); ok {
						return nil, err
					}
					return tc.last, nil
				})
				r, s := newTestACLRoleResource(t, fake)
				model := testManagedRole(t, s, "Read-Only")
				model.Timeouts = roleReadTimeout(s, "2s")
				prior := tfsdk.State{Schema: s}
				require.Empty(t, prior.Set(t.Context(), &model))
				response := resource.ReadResponse{State: prior}
				start := time.Now()
				r.Read(t.Context(), resource.ReadRequest{State: prior}, &response)
				if tc.wantError != "" {
					require.Len(t, response.Diagnostics.Errors(), 1)
					require.Equal(t, "Failed to read ACL role", response.Diagnostics.Errors()[0].Summary())
					require.Contains(t, response.Diagnostics.Errors()[0].Detail(), tc.wantError)
					require.True(t, prior.Raw.Equal(response.State.Raw))
					if tc.wantError == "403" {
						require.Equal(t, 1, gets)
						require.Zero(t, time.Since(start))
					} else {
						require.Greater(t, gets, 1)
						require.Equal(t, 2*time.Second, time.Since(start))
					}
					return
				}
				require.Empty(t, response.Diagnostics)
				require.Equal(t, 2, gets)
				var refreshed aclrole.AclRoleResourceModel
				require.Empty(t, response.State.Get(t.Context(), &refreshed))
				require.Equal(t, model.ID, refreshed.ID)
				require.Equal(t, types.StringValue("renamed"), refreshed.Name)
				require.True(t, model.Rule.Equal(refreshed.Rule), "omitted, explicitly empty and populated regions must survive refresh")
				require.Equal(t, model.Timeouts, refreshed.Timeouts)
			})
		})
	}
}

func TestAclRoleUpdateRequestAndState(t *testing.T) {
	for _, tc := range []struct {
		name                        string
		rename, changeRules         bool
		rejectWrite, failSecondPoll bool
	}{
		{name: "rename only", rename: true},
		{name: "rules only", changeRules: true},
		{name: "name and rules", rename: true, changeRules: true},
		{name: "timeout-only change skips API"},
		{name: "denied update retains previous state", changeRules: true, rejectWrite: true},
		{name: "acknowledged update retains plan when readiness fails", rename: true, changeRules: true, failSecondPoll: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				fake := testhelpers.NewFakeAPI()
				var body map[string]json.RawMessage
				puts, gets := 0, 0
				fake.Handle("PUT /acl/roles/42", func(req *http.Request) (any, error) {
					puts++
					if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
						return nil, err
					}
					if tc.rejectWrite {
						return nil, testhelpers.StatusError{Code: http.StatusForbidden}
					}
					return fake.RegisterTask("updateRole", 42), nil
				})
				fake.Handle("GET /acl/roles", func(*http.Request) (any, error) {
					gets++
					if tc.failSecondPoll && gets == 2 {
						return nil, testhelpers.StatusError{Code: http.StatusForbidden}
					}
					return json.RawMessage(`{"roles":[{"id":42,"status":"active","name":"stale-name"}]}`), nil
				})
				r, s := newTestACLRoleResource(t, fake)
				current := testManagedRole(t, s, "Read-Only")
				expected := current
				if !tc.rename && !tc.changeRules {
					expected.Timeouts = roleReadTimeout(s, "45s")
				}
				if tc.changeRules {
					expected.Rule = testManagedRole(t, s, "Read-Write").Rule
				}
				if tc.rename {
					expected.Name = types.StringValue("new-name")
				}
				prior := tfsdk.State{Schema: s}
				require.Empty(t, prior.Set(t.Context(), &current))
				planned := expected
				planned.ID = types.StringUnknown()
				plan := tfsdk.Plan{Schema: s}
				require.Empty(t, plan.Set(t.Context(), &planned))
				response := resource.UpdateResponse{State: prior}
				r.Update(t.Context(), resource.UpdateRequest{State: prior, Plan: plan}, &response)

				if tc.rename || tc.changeRules {
					require.Equal(t, 1, puts)
				} else {
					require.Zero(t, puts)
				}
				if tc.rename {
					require.JSONEq(t, `"new-name"`, string(body["name"]))
				} else {
					require.NotContains(t, body, "name")
				}
				if tc.changeRules {
					var rules []struct {
						RuleName  string
						Databases []map[string]any
					}
					require.NoError(t, json.Unmarshal(body["redisRules"], &rules))
					require.Len(t, rules, 1)
					require.Equal(t, "Read-Write", rules[0].RuleName)
					require.ElementsMatch(t, []map[string]any{
						{"subscriptionId": float64(10), "databaseId": float64(20)},
						{"subscriptionId": float64(10), "databaseId": float64(30)},
						{"subscriptionId": float64(11), "databaseId": float64(40), "regions": []any{"us-east-1"}},
					}, rules[0].Databases)
				} else {
					require.NotContains(t, body, "redisRules")
				}

				if tc.rejectWrite {
					require.Zero(t, gets)
					require.Len(t, response.Diagnostics.Errors(), 1)
					require.Equal(t, "Failed to update ACL role", response.Diagnostics.Errors()[0].Summary())
					require.True(t, prior.Raw.Equal(response.State.Raw))
					return
				}
				if puts != 0 {
					require.Equal(t, 2, gets)
				} else {
					require.Zero(t, gets)
				}
				if tc.failSecondPoll {
					require.Len(t, response.Diagnostics.Errors(), 1)
					require.Equal(t, "ACL role failed to become active", response.Diagnostics.Errors()[0].Summary())
					require.Contains(t, response.Diagnostics.Errors()[0].Detail(), "403")
				} else {
					require.Empty(t, response.Diagnostics)
				}
				var saved aclrole.AclRoleResourceModel
				require.Empty(t, response.State.Get(t.Context(), &saved))
				require.Equal(t, expected.ID, saved.ID)
				require.Equal(t, expected.Name, saved.Name)
				require.True(t, expected.Rule.Equal(saved.Rule))
				require.Equal(t, expected.Timeouts, saved.Timeouts)
			})
		})
	}
}

func roleReadTimeout(s schema.Schema, duration string) timeouts.Value {
	return timeouts.Value{Object: types.ObjectValueMust(s.Blocks["timeouts"].Type().(timeouts.Type).AttrTypes, map[string]attr.Value{
		"create": types.StringNull(), "read": types.StringValue(duration), "update": types.StringNull(), "delete": types.StringNull(),
	})}
}

func TestAclRoleRenameAfterImport(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		fake := testhelpers.NewFakeAPI()
		var putBodies []map[string]string
		fake.Handle("PUT /acl/roles/42", func(req *http.Request) (any, error) {
			var body map[string]string
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				return nil, err
			}
			putBodies = append(putBodies, body)
			return fake.RegisterTask("updateRole", 42), nil
		})
		gets := 0
		fake.Handle("GET /acl/roles", func(*http.Request) (any, error) {
			gets++
			return json.RawMessage(`{"roles":[{"id":42,"status":"active","name":"imported-role",
				"redisRules":[{"ruleName":"Read-Only","databases":[{"subscriptionId":10,"databaseId":20,"regions":[]}]}]}]}`), nil
		})
		r, s := newTestACLRoleResource(t, fake)
		imported := resource.ImportStateResponse{State: tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)}}
		r.(resource.ResourceWithImportState).ImportState(ctx, resource.ImportStateRequest{ID: "42"}, &imported)
		require.Empty(t, imported.Diagnostics)
		refreshed := resource.ReadResponse{State: imported.State}
		r.Read(ctx, resource.ReadRequest{State: imported.State}, &refreshed)
		require.Empty(t, refreshed.Diagnostics)
		var model aclrole.AclRoleResourceModel
		require.Empty(t, refreshed.State.Get(ctx, &model))
		require.Equal(t, types.StringValue("42"), model.ID)
		rules, diags := model.Rule.AsModels(ctx)
		require.Empty(t, diags)
		require.Len(t, rules, 1)
		databases, diags := rules[0].Database.AsModels(ctx)
		require.Empty(t, diags)
		require.Len(t, databases, 1)
		require.True(t, databases[0].Regions.IsNull(), "there is no prior configuration when importing an empty API region list")

		model.Name = types.StringValue("renamed")
		plan := tfsdk.Plan{Schema: s}
		require.Empty(t, plan.Set(ctx, &model))
		updated := resource.UpdateResponse{State: refreshed.State}
		r.Update(ctx, resource.UpdateRequest{Plan: plan, State: refreshed.State}, &updated)
		require.Empty(t, updated.Diagnostics)
		require.True(t, plan.Raw.Equal(updated.State.Raw))
		require.Equal(t, []map[string]string{{"name": "renamed"}}, putBodies)
		require.Equal(t, 3, gets, "one import refresh and two readiness polls")
	})
}
