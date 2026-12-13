package aclrule_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/RedisLabs/rediscloud-go-api/service/access_control_lists/redis_rules"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/aclrule"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
)

func newTestACLRuleResource(t *testing.T, fake *testhelpers.FakeAPI) (resource.Resource, schema.Schema) {
	t.Helper()
	r := aclrule.NewAclRuleResource()
	var configured resource.ConfigureResponse
	r.(resource.ResourceWithConfigure).Configure(t.Context(), resource.ConfigureRequest{ProviderData: testhelpers.NewAPIClient(t, fake)}, &configured)
	require.Empty(t, configured.Diagnostics)
	var def resource.SchemaResponse
	r.Schema(t.Context(), resource.SchemaRequest{}, &def)
	require.Empty(t, def.Diagnostics)
	return r, def.Schema
}

func aclRuleList(id int, name, rule, status string) redis_rules.ListRedisRulesResponse {
	return redis_rules.ListRedisRulesResponse{RedisRules: []*redis_rules.GetRedisRuleResponse{{
		ID: redis.Int(id), Name: redis.String(name), ACL: redis.String(rule), Status: redis.String(status),
	}}}
}

func createRulePlan(t *testing.T, def schema.Schema, name, rule string) (tfsdk.Plan, aclrule.AclRuleResourceModel) {
	t.Helper()
	model := aclrule.AclRuleResourceModel{
		ID: types.StringUnknown(), Name: types.StringValue(name), Rule: types.StringValue(rule),
		Timeouts: timeouts.Value{Object: types.ObjectNull(def.Blocks["timeouts"].Type().(timeouts.Type).AttrTypes)},
	}
	plan := tfsdk.Plan{Schema: def}
	require.Empty(t, plan.Set(t.Context(), &model))
	return plan, model
}

func TestAclRuleCreateState(t *testing.T) {
	active := ruleListRead{list: aclRuleList(42, "test-rule", "+@all", redis_rules.StatusActive)}
	pending := ruleListRead{list: aclRuleList(42, "test-rule", "+@all", redis_rules.StatusPending)}
	stale := ruleListRead{list: aclRuleList(42, "stale-name", "+@read", redis_rules.StatusActive)}
	rejected := testhelpers.StatusError{Code: http.StatusBadRequest, Body: map[string]string{"description": "request rejected"}}
	failedRead := ruleListRead{err: rejected}
	tests := []struct {
		name      string
		postError error
		reads     []ruleListRead
		success   bool
		wantError string
		wantID    string
	}{
		// Successful creates.
		{name: "active on first read", reads: []ruleListRead{active}, success: true, wantID: "42"},
		{name: "pending becomes active", reads: []ruleListRead{pending, active}, success: true, wantID: "42"},
		{name: "stale active rule preserves configured values", reads: []ruleListRead{stale}, success: true, wantID: "42"},
		// Failed creates.
		{name: "POST rejected", postError: rejected, wantError: "Failed to create ACL rule"},
		{name: "readiness check fails", reads: []ruleListRead{failedRead}, wantError: "ACL rule failed to become active", wantID: "42"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			fake := testhelpers.NewFakeAPI()
			fixture := newRuleCreateFixture(fake, tc.postError, tc.reads)
			r, def := newTestACLRuleResource(t, fake)
			plan, wantState := createRulePlan(t, def, "test-rule", "+@all")
			response := resource.CreateResponse{State: tfsdk.State{Schema: def}}
			r.Create(ctx, resource.CreateRequest{Plan: plan}, &response)

			requests, reads := fixture.calls()
			require.Equal(t, []map[string]string{{"name": "test-rule", "redisRule": "+@all"}}, requests)
			require.Equal(t, len(tc.reads), reads)
			if tc.wantID == "" {
				require.True(t, response.State.Raw.IsNull())
			} else {
				require.False(t, response.State.Raw.IsNull(), "Create must retain the ID returned by the API")
				var got aclrule.AclRuleResourceModel
				require.Empty(t, response.State.Get(ctx, &got))
				wantState.ID = types.StringValue(tc.wantID)
				require.Equal(t, wantState, got)
			}
			if tc.success {
				require.Empty(t, response.Diagnostics)
				return
			}
			require.Len(t, response.Diagnostics.Errors(), 1)
			require.Equal(t, tc.wantError, response.Diagnostics.Errors()[0].Summary())
		})
	}
}

type ruleCreateFixture struct {
	fake     *testhelpers.FakeAPI
	requests []map[string]string
	reads    int
}

// Each list request consumes one scripted response. Any extra request is a test failure.
func newRuleCreateFixture(fake *testhelpers.FakeAPI, postError error, reads []ruleListRead) *ruleCreateFixture {
	f := &ruleCreateFixture{fake: fake}
	create := func(req *http.Request) (any, error) {
		var payload map[string]string
		if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
			return nil, err
		}
		f.requests = append(f.requests, payload)
		if postError != nil {
			return nil, postError
		}
		return fake.RegisterTask("createRedisRule", 42), nil
	}
	list := func(*http.Request) (any, error) {
		f.reads++
		if f.reads > len(reads) {
			return nil, fmt.Errorf("unexpected rule read %d", f.reads)
		}
		reply := reads[f.reads-1]
		return reply.list, reply.err
	}
	fake.Handle("POST /acl/redisRules", create)
	fake.Handle("GET /acl/redisRules", list)
	return f
}

func (f *ruleCreateFixture) calls() (requests []map[string]string, reads int) {
	f.fake.WithHandlersPaused(func() { requests, reads = f.requests, f.reads })
	return requests, reads
}

func TestAclRuleCreateTaskTimesOutBeforeReturningResourceID(t *testing.T) {
	// Fake time exercises the real SDK polling deadline. See https://go.dev/blog/synctest.
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		fake := testhelpers.NewFakeAPI()
		fixture := newRuleCreateFixture(fake, nil, nil)
		polls := 0
		taskReceived := func(*http.Request) (any, error) {
			polls++
			return map[string]string{"taskId": "task-1", "status": "received"}, nil
		}
		fake.Handle("GET /tasks/task-1", taskReceived)

		r, def := newTestACLRuleResource(t, fake)
		plan, _ := createRulePlan(t, def, "queued-rule", "+@read")
		response := resource.CreateResponse{State: tfsdk.State{Schema: def}}
		r.Create(ctx, resource.CreateRequest{Plan: plan}, &response)

		requests, reads := fixture.calls()
		require.Equal(t, []map[string]string{{"name": "queued-rule", "redisRule": "+@read"}}, requests)
		fake.WithHandlersPaused(func() { require.Greater(t, polls, 1) })
		require.Zero(t, reads)
		require.Len(t, response.Diagnostics.Errors(), 1)
		require.Equal(t, "Failed to create ACL rule", response.Diagnostics.Errors()[0].Summary())
		require.Contains(t, response.Diagnostics.Errors()[0].Detail(), context.DeadlineExceeded.Error())
		require.True(t, response.State.Raw.IsNull())
	})
}
