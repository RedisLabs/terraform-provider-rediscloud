package pro

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/RedisLabs/rediscloud-go-api/service/databases"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestProDatabaseCreateRetainsIdentityAfterUpdateFails(t *testing.T) {
	ctx := t.Context()
	schema := databaseSchema(t)
	api := &fakeProDatabaseAPI{nextID: 42, db: readyDatabase(42), publicAccess: redis.Bool(true), updateErr: errors.New("update rejected")}
	plan := testDatabasePlan()
	plan.RedisVersionActual = types.StringUnknown()
	resp := resource.CreateResponse{State: tfsdk.State{Schema: schema}}
	readyResource(api).Create(ctx, resource.CreateRequest{Plan: mustPlan(t, schema, plan)}, &resp)
	require.True(t, resp.Diagnostics.HasError())
	require.Contains(t, resp.Diagnostics.Errors()[0].Detail(), "update rejected")
	require.True(t, resp.State.Raw.IsFullyKnown())
	var state ProDatabaseModel
	require.Empty(t, resp.State.Get(ctx, &state))
	require.Equal(t, "10/42", state.ID.ValueString())
	require.Equal(t, int64(42), state.DbID.ValueInt64())
	require.Equal(t, plan.Name, state.Name)
	require.True(t, state.RedisVersionActual.IsNull())
}

func TestProDatabaseUpdateRecoveryState(t *testing.T) {
	ctx := t.Context()
	schema := databaseSchema(t)
	for _, tc := range []struct {
		name         string
		upgradeErr   error
		putErr       error
		wantError    string
		savedVersion string
		retryUpgrade bool
	}{
		{"rejected upgrade can be retried", errors.New("upgrade rejected"), nil, "upgrade rejected", "7.4", true},
		{"completed upgrade survives rejected rename", nil, errors.New("rename rejected"), "rename rejected", "8.2", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := &fakeProDatabaseAPI{db: readyDatabase(42), publicAccess: redis.Bool(true), updateErr: tc.putErr, upgradeErr: tc.upgradeErr}
			r := readyResource(api)
			before := testDatabasePlan()
			before.ID, before.DbID = types.StringValue("10/42"), types.Int64Value(42)
			before.RedisVersionActual = types.StringValue("7.4")
			oldState := tfsdk.State{Schema: schema, Raw: mustPlan(t, schema, before).Raw}
			plan := before
			plan.Name, plan.RedisVersion = types.StringValue("renamed"), types.StringValue("8.2")
			plan.RedisVersionActual = types.StringUnknown()
			req := resource.UpdateRequest{State: oldState, Plan: mustPlan(t, schema, plan)}
			resp := resource.UpdateResponse{State: oldState}
			r.Update(ctx, req, &resp)
			require.True(t, resp.Diagnostics.HasError())
			require.Contains(t, resp.Diagnostics.Errors()[0].Detail(), tc.wantError)
			require.True(t, resp.State.Raw.IsFullyKnown())
			var saved ProDatabaseModel
			require.Empty(t, resp.State.Get(ctx, &saved))
			require.Equal(t, before.ID, saved.ID)
			require.Equal(t, before.Name, saved.Name)
			require.Equal(t, tc.savedVersion, saved.RedisVersion.ValueString())

			api.upgraded, api.upgradeErr, api.updateErr = "", nil, nil
			req.State = resp.State
			retry := resource.UpdateResponse{State: resp.State}
			r.Update(ctx, req, &retry)
			require.False(t, retry.Diagnostics.HasError(), retry.Diagnostics)
			require.Equal(t, tc.retryUpgrade, api.upgraded == "8.2")
			require.Equal(t, "renamed", redis.StringValue(api.updated.Name))
		})
	}
}

type scriptedProDatabaseReads struct {
	*fakeProDatabaseAPI
	// Repeat the final response to model a database that never changes visibility.
	reads []error
	calls int
}

func (f *scriptedProDatabaseReads) Get(_ context.Context, _, _ int) (*databases.Database, error) {
	err := f.reads[min(f.calls, len(f.reads)-1)]
	f.calls++
	if err != nil {
		return nil, err
	}
	return f.db, nil
}

func TestProDatabaseReadRetriesOnlyAbsence(t *testing.T) {
	missing := &databases.NotFound{}
	for _, tc := range []struct {
		name      string
		reads     []error
		success   bool
		wantError string
	}{
		{"temporarily missing then visible", []error{missing, nil}, true, ""},
		{"forbidden", []error{errors.New("permission denied")}, false, "permission denied"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := &scriptedProDatabaseReads{fakeProDatabaseAPI: &fakeProDatabaseAPI{db: readyDatabase(42), publicAccess: redis.Bool(true)}, reads: tc.reads}
			model := testDatabasePlan()
			model.ID = types.StringValue("10/42")
			var diags diag.Diagnostics
			readyResource(api).readDatabase(t.Context(), &model, &diags, time.Second)
			require.Equal(t, len(tc.reads), api.calls)
			require.Equal(t, "10/42", model.ID.ValueString())
			if tc.success {
				require.False(t, diags.HasError(), diags)
				require.Equal(t, int64(42), model.DbID.ValueInt64())
				return
			}
			require.True(t, diags.HasError())
			require.Contains(t, diags.Errors()[0].Detail(), tc.wantError)
		})
	}
}

func TestProDatabaseDeleteVerifiesAbsence(t *testing.T) {
	missing := &databases.NotFound{}
	for _, tc := range []struct {
		name      string
		reads     []error
		success   bool
		wantError string
	}{
		{"visible after task completion then missing", []error{nil, missing}, true, ""},
		{"GET forbidden after task completion", []error{errors.New("permission denied")}, false, "permission denied"},
		{"still visible at timeout", []error{nil}, false, "still visible after deletion"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := &scriptedProDatabaseReads{fakeProDatabaseAPI: &fakeProDatabaseAPI{db: readyDatabase(42)}, reads: tc.reads}
			model := testDatabasePlan()
			model.ID = types.StringValue("10/42")
			var diags diag.Diagnostics
			readyResource(api).deleteDatabase(t.Context(), &model, &diags, 100*time.Millisecond)
			require.True(t, api.deleted)
			require.GreaterOrEqual(t, api.calls, len(tc.reads))
			if tc.success {
				require.False(t, diags.HasError(), diags)
				return
			}
			require.True(t, diags.HasError())
			require.Contains(t, diags.Errors()[0].Detail(), tc.wantError)
			require.Equal(t, "10/42", model.ID.ValueString())
		})
	}
}

func TestProDatabaseDeleteRetriesAfterAmbiguousAbsence(t *testing.T) {
	missing := &databases.NotFound{}
	for _, tc := range []struct {
		name       string
		reads      []error
		wantDelete bool
	}{
		{"previous delete already completed", []error{missing}, false},
		{"database visible after a stale 404", []error{nil, missing}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := &scriptedProDatabaseReads{fakeProDatabaseAPI: &fakeProDatabaseAPI{db: readyDatabase(42)}, reads: tc.reads}
			r := readyResource(api)
			waits := 0
			r.waitForDatabaseActive = func(context.Context, int, int, time.Duration) error {
				waits++
				if waits == 1 {
					return missing
				}
				return nil
			}
			model := testDatabasePlan()
			model.ID = types.StringValue("10/42")
			var diags diag.Diagnostics
			r.deleteDatabase(t.Context(), &model, &diags, time.Second)
			require.False(t, diags.HasError(), diags)
			require.Equal(t, tc.wantDelete, api.deleted)
			require.Equal(t, len(tc.reads), api.calls)
		})
	}
}

func ProDatabaseBackupTestFactory(backup *databases.Backup) (func() resource.Resource, *databases.UpdateDatabase) {
	db := readyDatabase(42)
	db.Backup = backup
	api := &fakeProDatabaseAPI{nextID: 42, db: db, publicAccess: redis.Bool(true)}
	return func() resource.Resource { return readyResource(api) }, &api.updated
}
