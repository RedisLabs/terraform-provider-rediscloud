package aclrule_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/RedisLabs/rediscloud-go-api/service/access_control_lists/redis_rules"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/aclrule"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
)

func TestAclRuleReadAfterMissingListEntry(t *testing.T) {
	reader := managedRuleValues{id: "42", name: "test-rule", rule: "+@read"}
	writer := managedRuleValues{id: "42", name: "test-rule", rule: "+@all"}
	missing := ruleListRead{list: aclRuleList(77, "another-rule", "+@read", redis_rules.StatusActive)}
	visible := ruleListRead{list: aclRuleList(42, "test-rule", "+@all", redis_rules.StatusActive)}
	forbidden := ruleListRead{err: testhelpers.StatusError{Code: http.StatusForbidden}}

	tests := []struct {
		name        string
		prior       managedRuleValues
		reads       []ruleListRead
		wantGETs    int
		wantState   managedRuleValues
		success     bool
		wantError   string
		wantTimeout bool
	}{
		// These cases should succeed.
		{
			name: "reappearing rule refreshes externally changed ACL", prior: reader,
			reads: []ruleListRead{missing, visible}, wantGETs: 2, wantState: writer, success: true,
		},
		// These cases should fail.
		{
			name: "persistent omission retains ownership at the read deadline", prior: reader,
			reads: []ruleListRead{missing}, wantGETs: 3, wantState: reader,
			success: false, wantError: "redisRule 42 not found", wantTimeout: true,
		},
		{
			name: "forbidden list fails immediately", prior: reader,
			reads: []ruleListRead{forbidden}, wantGETs: 1, wantState: reader, success: false, wantError: "403",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// The retry deadline advances without wall-clock sleeps: https://go.dev/blog/synctest.
			synctest.Test(t, func(t *testing.T) {
				api := newManagedRuleAPI(tc.reads)
				r, s := newTestACLRuleResource(t, api.fake)
				prior := tc.prior.state(t, s)
				response := resource.ReadResponse{State: prior}

				start := time.Now()
				r.Read(t.Context(), resource.ReadRequest{State: prior}, &response)

				api.checkRequests(t, tc.wantGETs, nil)
				require.Equal(t, tc.wantState.state(t, s).Raw, response.State.Raw)
				checkRuleRefreshResult(t, response.Diagnostics, time.Since(start), tc.success, tc.wantError, tc.wantTimeout)
			})
		})
	}
}

func TestAclRuleUpdate(t *testing.T) {
	reader := managedRuleValues{id: "42", name: "test-rule", rule: "+@read"}
	writer := managedRuleValues{id: "42", name: "test-rule", rule: "+@all"}
	renamed := managedRuleValues{id: "42", name: "renamed-rule", rule: "+@read"}
	renamedWriter := managedRuleValues{id: "42", name: "renamed-rule", rule: "+@all"}
	stale := ruleListRead{list: aclRuleList(42, "stale-name", "+@read", redis_rules.StatusActive)}
	forbidden := ruleListRead{err: testhelpers.StatusError{Code: http.StatusForbidden}}

	tests := []struct {
		name      string
		prior     managedRuleValues
		plan      managedRuleValues
		reads     []ruleListRead
		wantGETs  int
		wantPUTs  []map[string]string
		wantError string
	}{
		{
			name: "ACL edit preserves the configured ACL after stale readiness", prior: reader, plan: writer,
			reads: []ruleListRead{stale}, wantGETs: 1,
			wantPUTs: []map[string]string{{"redisRule": "+@all"}},
		},
		{
			name: "rename omits the unchanged ACL", prior: reader, plan: renamed,
			reads: []ruleListRead{stale}, wantGETs: 1,
			wantPUTs: []map[string]string{{"name": "renamed-rule"}},
		},
		{
			name: "rename and ACL edit send both fields", prior: reader, plan: renamedWriter,
			reads: []ruleListRead{stale}, wantGETs: 1,
			wantPUTs: []map[string]string{{"name": "renamed-rule", "redisRule": "+@all"}},
		},
		{name: "unchanged remote fields skip the API", prior: reader, plan: reader},
		{
			name: "forbidden readiness after accepted edit retains ownership", prior: reader, plan: writer,
			reads: []ruleListRead{forbidden}, wantGETs: 1,
			wantPUTs:  []map[string]string{{"redisRule": "+@all"}},
			wantError: "403",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				api := newManagedRuleAPI(tc.reads)
				r, s := newTestACLRuleResource(t, api.fake)
				prior := tc.prior.state(t, s)
				plan := tfsdk.Plan{Schema: s, Raw: tc.plan.state(t, s).Raw}
				require.Empty(t, plan.SetAttribute(t.Context(), path.Root("id"), types.StringUnknown()))
				response := resource.UpdateResponse{State: prior}

				r.Update(t.Context(), resource.UpdateRequest{State: prior, Plan: plan}, &response)

				api.checkRequests(t, tc.wantGETs, tc.wantPUTs)
				require.Equal(t, tc.plan.state(t, s).Raw, response.State.Raw)
				if tc.wantError == "" {
					require.Empty(t, response.Diagnostics)
					return
				}
				require.Len(t, response.Diagnostics.Errors(), 1)
				require.Equal(t, "ACL rule failed to become active", response.Diagnostics.Errors()[0].Summary())
				require.Contains(t, response.Diagnostics.Errors()[0].Detail(), tc.wantError)
			})
		})
	}
}

const ruleRefreshTimeout = 2 * time.Second

type managedRuleValues struct {
	id, name, rule string
}

func (v managedRuleValues) state(t *testing.T, s schema.Schema) tfsdk.State {
	t.Helper()
	duration := types.StringValue(ruleRefreshTimeout.String())
	timeoutAttrs := s.Blocks["timeouts"].Type().(timeouts.Type).AttrTypes
	model := aclrule.AclRuleResourceModel{
		ID: types.StringValue(v.id), Name: types.StringValue(v.name), Rule: types.StringValue(v.rule),
		Timeouts: timeouts.Value{Object: types.ObjectValueMust(timeoutAttrs, map[string]attr.Value{
			"create": types.StringNull(), "read": duration, "update": duration, "delete": types.StringNull(),
		})},
	}
	state := tfsdk.State{Schema: s}
	require.Empty(t, state.Set(t.Context(), &model))
	return state
}

type ruleListRead struct {
	list redis_rules.ListRedisRulesResponse
	err  error
}

type managedRuleAPI struct {
	fake *testhelpers.FakeAPI
	gets int
	puts []map[string]string
}

// The last scripted reply repeats so a persistent omission lasts until the operation deadline.
func newManagedRuleAPI(reads []ruleListRead) *managedRuleAPI {
	api := &managedRuleAPI{fake: testhelpers.NewFakeAPI()}
	list := func(*http.Request) (any, error) {
		api.gets++
		if len(reads) == 0 {
			return nil, fmt.Errorf("unexpected rule read %d", api.gets)
		}
		read := reads[min(api.gets-1, len(reads)-1)]
		return read.list, read.err
	}
	update := func(req *http.Request) (any, error) {
		var payload map[string]string
		if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
			return nil, err
		}
		api.puts = append(api.puts, payload)
		return api.fake.RegisterTask("updateRedisRule", 42), nil
	}
	api.fake.Handle("GET /acl/redisRules", list)
	api.fake.Handle("PUT /acl/redisRules/42", update)
	return api
}

func (api *managedRuleAPI) checkRequests(t *testing.T, wantGETs int, wantPUTs []map[string]string) {
	t.Helper()
	check := func() {
		require.Equal(t, wantGETs, api.gets)
		require.Equal(t, wantPUTs, api.puts)
	}
	api.fake.WithHandlersPaused(check)
}

func checkRuleRefreshResult(t *testing.T, diagnostics diag.Diagnostics, elapsed time.Duration, success bool, wantError string, wantTimeout bool) {
	t.Helper()
	if success {
		require.Empty(t, diagnostics)
		return
	}
	require.Len(t, diagnostics.Errors(), 1)
	require.Equal(t, "Failed to read ACL rule", diagnostics.Errors()[0].Summary())
	require.Contains(t, diagnostics.Errors()[0].Detail(), wantError)
	if wantTimeout {
		require.Equal(t, ruleRefreshTimeout, elapsed)
	}
}
