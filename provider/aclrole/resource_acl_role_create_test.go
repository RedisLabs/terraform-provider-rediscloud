package aclrole_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"testing/synctest"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/aclrole"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
)

func TestAclRoleCreateState(t *testing.T) {
	active := json.RawMessage(`{"roles":[{"id":42,"status":"active","name":"stale-name"}]}`)
	pending := json.RawMessage(`{"roles":[{"id":42,"status":"pending"}]}`)

	rejected := testhelpers.StatusError{Code: http.StatusBadRequest, Body: map[string]string{"description": "request rejected"}}

	for _, tc := range []struct {
		name       string
		postError  error
		reads      []any
		diagnostic string
	}{
		{name: "rejected create", postError: rejected, diagnostic: "Failed to create ACL role"},
		{name: "readiness check fails", reads: []any{rejected}, diagnostic: "ACL role failed to become active"},
		{name: "second readiness check fails", reads: []any{active, rejected}, diagnostic: "ACL role failed to become active"},
		{name: "readiness returns stale attributes", reads: []any{active, active}},
		{name: "role becomes pending again before settling", reads: []any{active, pending, active}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := testhelpers.NewFakeAPI()
			creates, reads := 0, 0
			var payload struct {
				Name       string
				RedisRules []json.RawMessage
			}
			fake.Handle("POST /acl/roles", func(req *http.Request) (any, error) {
				creates++
				if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
					return nil, err
				}
				if tc.postError != nil {
					return nil, tc.postError
				}
				return fake.RegisterTask("createRole", 42), nil
			})
			fake.Handle("GET /acl/roles", func(*http.Request) (any, error) {
				reads++
				if reads > len(tc.reads) {
					return nil, fmt.Errorf("unexpected role read %d", reads)
				}
				result := tc.reads[reads-1]
				if err, ok := result.(error); ok {
					return nil, err
				}
				return result, nil
			})

			ctx := t.Context()
			r, s := newTestACLRoleResource(t, fake)
			plan := tfsdk.Plan{Schema: s}
			model := testManagedRole(t, s, "Read-Only")
			model.ID = types.StringUnknown()
			require.Empty(t, plan.Set(ctx, &model))
			response := resource.CreateResponse{State: tfsdk.State{Schema: s}}
			// Advance the two active checks and their 15-second settling delay on the test clock.
			synctest.Test(t, func(t *testing.T) {
				r.Create(t.Context(), resource.CreateRequest{Plan: plan}, &response)
			})

			require.Equal(t, 1, creates)
			require.Equal(t, model.Name.ValueString(), payload.Name)
			require.Len(t, payload.RedisRules, 1)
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
			require.False(t, response.State.Raw.IsNull(), "create lost state after CAPI returned role ID 42")
			var state aclrole.AclRoleResourceModel
			require.Empty(t, response.State.Get(ctx, &state))
			require.Equal(t, types.StringValue("42"), state.ID)
			require.Equal(t, model.Name, state.Name)
			require.True(t, model.Rule.Equal(state.Rule), "expected %s, got %s", model.Rule, state.Rule)
			require.Equal(t, model.Timeouts, state.Timeouts)
		})
	}
}

func newTestACLRoleResource(t *testing.T, fake *testhelpers.FakeAPI) (resource.Resource, schema.Schema) {
	t.Helper()
	ctx := t.Context()
	r := aclrole.NewAclRoleResource()
	var configured resource.ConfigureResponse
	r.(resource.ResourceWithConfigure).Configure(ctx, resource.ConfigureRequest{ProviderData: testhelpers.NewAPIClient(t, fake)}, &configured)
	require.Empty(t, configured.Diagnostics)
	var schema resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schema)
	require.Empty(t, schema.Diagnostics)
	return r, schema.Schema
}

func testManagedRole(t *testing.T, s schema.Schema, ruleName string) aclrole.AclRoleResourceModel {
	t.Helper()
	ctx := t.Context()
	databases, diags := types.SetValueFrom(ctx, aclrole.NewRuleDatabaseSetType().ElemType, []aclrole.RuleDatabaseModel{
		{Subscription: types.Int64Value(10), Database: types.Int64Value(20), Regions: types.SetNull(types.StringType)},
		{Subscription: types.Int64Value(10), Database: types.Int64Value(30), Regions: types.SetValueMust(types.StringType, []attr.Value{})},
		{Subscription: types.Int64Value(11), Database: types.Int64Value(40), Regions: types.SetValueMust(types.StringType, []attr.Value{types.StringValue("us-east-1")})},
	})
	require.Empty(t, diags)
	rules, diags := types.SetValueFrom(ctx, aclrole.NewRuleSetType().ElemType, []aclrole.RuleModel{
		{Name: types.StringValue(ruleName), Database: aclrole.RuleDatabaseSetValue{SetValue: databases}},
	})
	require.Empty(t, diags)
	return aclrole.AclRoleResourceModel{
		ID:       types.StringValue("42"),
		Name:     types.StringValue("test-role"),
		Rule:     aclrole.RuleSetValue{SetValue: rules},
		Timeouts: timeouts.Value{Object: types.ObjectNull(s.Blocks["timeouts"].Type().(timeouts.Type).AttrTypes)},
	}
}
