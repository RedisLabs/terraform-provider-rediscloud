package pro_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/RedisLabs/rediscloud-go-api/service/databases"
	"github.com/RedisLabs/rediscloud-go-api/service/subscriptions"
	"github.com/RedisLabs/rediscloud-go-api/service/tags"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/pro"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
)

type proDatabaseFixture struct {
	api          *testhelpers.FakeAPI
	db           *databases.Database
	publicAccess bool
	// Scripted GETs include readiness checks. Repeat the last response to model a timeout.
	reads             []error
	subscriptionReads []error
	createErr         error
	updateErr         error
	upgradeErr        error
	getTagsErr        error
	putTagsErr        error
	dbTags            tags.AllTags
	requests          databaseRequests
}

type databaseRequests struct {
	created                databases.CreateDatabase
	updated                databases.UpdateDatabase
	upgrades               []string
	deleted                bool
	gets, subscriptionGets int
}

func newProDatabaseFixture() *proDatabaseFixture {
	db := pro.ReadyProDatabase(42)
	f := &proDatabaseFixture{api: testhelpers.NewFakeAPI(), db: db, publicAccess: true}
	const endpoint = "/subscriptions/10/databases/42"
	f.api.Handle("GET /subscriptions/10", f.getSubscription)
	f.api.Handle("POST /subscriptions/10/databases", f.create)
	f.api.Handle("GET "+endpoint, f.get)
	f.api.Handle("PUT "+endpoint, f.update)
	f.api.Handle("POST "+endpoint+"/upgrade", f.upgrade)
	f.api.Handle("DELETE "+endpoint, f.delete)
	f.api.Handle("GET "+endpoint+"/tags", f.getTags)
	f.api.Handle("PUT "+endpoint+"/tags", f.putTags)
	return f
}

func (f *proDatabaseFixture) getSubscription(*http.Request) (any, error) {
	f.requests.subscriptionGets++
	if len(f.subscriptionReads) > 0 {
		if err := f.subscriptionReads[min(f.requests.subscriptionGets, len(f.subscriptionReads))-1]; err != nil {
			return nil, err
		}
	}
	return subscriptions.Subscription{Status: redis.String(subscriptions.SubscriptionStatusActive), PublicEndpointAccess: redis.Bool(f.publicAccess)}, nil
}

func (f *proDatabaseFixture) create(req *http.Request) (any, error) {
	if err := json.NewDecoder(req.Body).Decode(&f.requests.created); err != nil {
		return nil, err
	}
	if f.createErr != nil {
		return nil, f.createErr
	}
	return f.api.RegisterTask("createDatabase", 42), nil
}

func (f *proDatabaseFixture) get(*http.Request) (any, error) {
	f.requests.gets++
	if len(f.reads) > 0 {
		return f.db, f.reads[min(f.requests.gets, len(f.reads))-1]
	}
	if f.requests.deleted {
		return nil, testhelpers.NotFound()
	}
	return f.db, nil
}

func (f *proDatabaseFixture) update(req *http.Request) (any, error) {
	var update databases.UpdateDatabase
	if err := json.NewDecoder(req.Body).Decode(&update); err != nil {
		return nil, err
	}
	f.requests.updated = update
	if f.updateErr != nil {
		return nil, f.updateErr
	}
	if update.RemoteBackup != nil && update.RemoteBackup.Active != nil && !*update.RemoteBackup.Active {
		f.db.Backup = nil
	}
	f.db.Name = update.Name
	if update.SourceIP != nil {
		f.db.Security.SourceIPs = update.SourceIP
	}
	return f.api.RegisterTask("updateDatabase", 42), nil
}

func (f *proDatabaseFixture) upgrade(req *http.Request) (any, error) {
	var upgrade databases.UpgradeRedisVersion
	if err := json.NewDecoder(req.Body).Decode(&upgrade); err != nil {
		return nil, err
	}
	f.requests.upgrades = append(f.requests.upgrades, redis.StringValue(upgrade.TargetRedisVersion))
	if f.upgradeErr != nil {
		return nil, f.upgradeErr
	}
	f.db.RedisVersion = upgrade.TargetRedisVersion
	return f.api.RegisterTask("upgradeDatabase", 42), nil
}

func (f *proDatabaseFixture) delete(*http.Request) (any, error) {
	f.requests.deleted = true
	return f.api.RegisterTask("deleteDatabase", 42), nil
}

func (f *proDatabaseFixture) getTags(*http.Request) (any, error) {
	return f.dbTags, f.getTagsErr
}

func (f *proDatabaseFixture) putTags(req *http.Request) (any, error) {
	if f.putTagsErr != nil {
		return nil, f.putTagsErr
	}
	if err := json.NewDecoder(req.Body).Decode(&f.dbTags); err != nil {
		return nil, err
	}
	return f.dbTags, nil
}

func (f *proDatabaseFixture) snapshot() databaseRequests {
	var requests databaseRequests
	f.api.WithHandlersPaused(func() { requests = f.requests })
	return requests
}

func (f *proDatabaseFixture) resource(t *testing.T) resource.Resource {
	t.Helper()
	r := pro.NewProDatabaseResource()
	var resp resource.ConfigureResponse
	r.(resource.ResourceWithConfigure).Configure(t.Context(), resource.ConfigureRequest{ProviderData: testhelpers.NewAPIClient(t, f.api)}, &resp)
	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
	return r
}

func databaseState(t *testing.T, model pro.ProDatabaseModel) tfsdk.State {
	t.Helper()
	return tfsdk.State(pro.ProDatabaseTestPlan(t, model))
}

func existingDatabase() pro.ProDatabaseModel {
	model := pro.ProDatabaseTestModel()
	model.ID, model.DbID = types.StringValue("10/42"), types.Int64Value(42)
	return model
}

func TestProDatabaseCRUDWithFakeAPI(t *testing.T) {
	ctx := t.Context()
	f := newProDatabaseFixture()
	r := f.resource(t)
	model := pro.ProDatabaseTestModel()
	model.RedisVersion = types.StringValue("7.2")
	tagMap, diags := types.MapValueFrom(ctx, types.StringType, map[string]string{"team": "platform"})
	require.Empty(t, diags)
	model.Tags = tagMap
	f.db.RedisVersion = redis.String("7.2")
	plan := pro.ProDatabaseTestPlan(t, model)
	create := resource.CreateResponse{State: tfsdk.State{Schema: plan.Schema}}
	r.Create(ctx, resource.CreateRequest{Plan: plan}, &create)
	require.False(t, create.Diagnostics.HasError(), create.Diagnostics)
	var created pro.ProDatabaseModel
	require.Empty(t, create.State.Get(ctx, &created))
	require.Equal(t, "10/42", created.ID.ValueString())
	require.Equal(t, int64(42), created.DbID.ValueInt64())
	require.Equal(t, "generated", created.Password.ValueString())
	require.True(t, model.Tags.Equal(created.Tags))
	requests := f.snapshot()
	require.Equal(t, "example", redis.StringValue(requests.created.Name))
	require.NotEmpty(t, requests.updated.SourceIP)
	require.Equal(t, "0.0.0.0/0", redis.StringValue(requests.updated.SourceIP[0]))
	require.NotNil(t, requests.updated.Alerts)
	require.Empty(t, *requests.updated.Alerts)

	read := resource.ReadResponse{State: create.State}
	r.Read(ctx, resource.ReadRequest{State: create.State}, &read)
	require.False(t, read.Diagnostics.HasError(), read.Diagnostics)

	f.api.WithHandlersPaused(func() { f.publicAccess = false })
	model.RedisVersion = types.StringValue("7.4")
	update := resource.UpdateResponse{State: read.State}
	r.Update(ctx, resource.UpdateRequest{State: read.State, Plan: pro.ProDatabaseTestPlan(t, model)}, &update)
	require.False(t, update.Diagnostics.HasError(), update.Diagnostics)
	requests = f.snapshot()
	require.Equal(t, []string{"7.4"}, requests.upgrades)
	require.NotEmpty(t, requests.updated.SourceIP)
	require.Equal(t, "10.0.0.0/8", redis.StringValue(requests.updated.SourceIP[0]))
	var updated pro.ProDatabaseModel
	require.Empty(t, update.State.Get(ctx, &updated))
	require.Equal(t, created.ID, updated.ID)
	require.Equal(t, "7.4", updated.RedisVersionActual.ValueString())

	var deleted resource.DeleteResponse
	r.Delete(ctx, resource.DeleteRequest{State: update.State}, &deleted)
	require.False(t, deleted.Diagnostics.HasError(), deleted.Diagnostics)
	require.True(t, f.snapshot().deleted)
}

func TestProDatabaseCreateRetainsIdentityAfterUpdateFails(t *testing.T) {
	f := newProDatabaseFixture()
	f.updateErr = forbidden("update rejected")
	model := pro.ProDatabaseTestModel()
	model.RedisVersionActual = types.StringUnknown()
	plan := pro.ProDatabaseTestPlan(t, model)
	resp := resource.CreateResponse{State: tfsdk.State{Schema: plan.Schema}}
	f.resource(t).Create(t.Context(), resource.CreateRequest{Plan: plan}, &resp)
	require.True(t, resp.Diagnostics.HasError())
	require.Contains(t, resp.Diagnostics.Errors()[0].Detail(), "update rejected")
	require.True(t, resp.State.Raw.IsFullyKnown())
	var state pro.ProDatabaseModel
	require.Empty(t, resp.State.Get(t.Context(), &state))
	require.Equal(t, "10/42", state.ID.ValueString())
	require.Equal(t, int64(42), state.DbID.ValueInt64())
	require.Equal(t, model.Name, state.Name)
	require.True(t, state.RedisVersionActual.IsNull())
}

func TestProDatabaseCreateRetainsIdentityAfterRefreshFails(t *testing.T) {
	f := newProDatabaseFixture()
	f.getTagsErr = forbidden("refresh rejected")
	model := pro.ProDatabaseTestModel()
	model.RedisVersionActual = types.StringUnknown()
	plan := pro.ProDatabaseTestPlan(t, model)
	resp := resource.CreateResponse{State: tfsdk.State{Schema: plan.Schema}}

	f.resource(t).Create(t.Context(), resource.CreateRequest{Plan: plan}, &resp)

	requests := f.snapshot()
	require.NotNil(t, requests.created.Name)
	require.NotNil(t, requests.updated.Name)
	require.True(t, resp.Diagnostics.HasError())
	require.Equal(t, "Failed to read database tags", resp.Diagnostics.Errors()[0].Summary())
	require.Contains(t, resp.Diagnostics.Errors()[0].Detail(), "refresh rejected")
	require.True(t, resp.State.Raw.IsFullyKnown())
	var state pro.ProDatabaseModel
	require.Empty(t, resp.State.Get(t.Context(), &state))
	require.Equal(t, "10/42", state.ID.ValueString())
	require.Equal(t, int64(42), state.DbID.ValueInt64())
	require.True(t, state.RedisVersionActual.IsNull())
}

func forbidden(message string) error {
	return testhelpers.StatusError{Code: http.StatusForbidden, Body: map[string]string{"description": message}}
}

func TestProDatabaseInvalidUpdateDoesNotUpgrade(t *testing.T) {
	f := newProDatabaseFixture()
	f.publicAccess = false
	before := existingDatabase()
	before.RedisVersionActual = types.StringValue("7.4")
	before.EnablePasswordless = types.BoolValue(true)
	before.Password = types.StringValue("")
	plan := before
	plan.EnablePasswordless = types.BoolValue(false)
	plan.RedisVersion = types.StringValue("8.2")
	req := resource.UpdateRequest{State: databaseState(t, before), Plan: pro.ProDatabaseTestPlan(t, plan)}
	resp := resource.UpdateResponse{State: req.State}
	f.resource(t).Update(t.Context(), req, &resp)
	require.True(t, resp.Diagnostics.HasError())
	require.Contains(t, resp.Diagnostics.Errors()[0].Detail(), "when disabling passwordless mode")
	require.Empty(t, f.snapshot().upgrades)
	require.Nil(t, f.snapshot().updated.Name)
	require.True(t, resp.State.Raw.Equal(req.State.Raw))
}

func TestProDatabaseConfiguredSourceIPs(t *testing.T) {
	for _, tc := range []struct {
		name         string
		publicAccess bool
		ips          []string
		success      bool
	}{
		{name: "private ranges on a public subscription", publicAccess: true, ips: []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10"}, success: true},
		{name: "custom range", publicAccess: true, ips: []string{"10.9.0.0/16"}, success: true},
		{name: "public range on a private subscription", publicAccess: false, ips: []string{"0.0.0.0/0"}, success: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			f := newProDatabaseFixture()
			f.publicAccess = tc.publicAccess
			model := pro.ProDatabaseTestModel()
			ips, diags := types.SetValueFrom(ctx, types.StringType, tc.ips)
			require.Empty(t, diags)
			model.SourceIPs = ips
			plan := pro.ProDatabaseTestPlan(t, model)
			resp := resource.CreateResponse{State: tfsdk.State{Schema: plan.Schema}}
			r := f.resource(t)
			r.Create(ctx, resource.CreateRequest{Plan: plan}, &resp)
			requests := f.snapshot()
			if !tc.success {
				require.True(t, resp.Diagnostics.HasError())
				require.Contains(t, resp.Diagnostics.Errors()[0].Detail(), "Public access is disabled")
				require.Nil(t, requests.created.Name)
				require.Nil(t, requests.updated.Name)
				return
			}
			require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
			require.ElementsMatch(t, tc.ips, redis.StringSliceValue(requests.created.SourceIP...))
			require.ElementsMatch(t, tc.ips, redis.StringSliceValue(requests.updated.SourceIP...))
			var saved pro.ProDatabaseModel
			require.Empty(t, resp.State.Get(ctx, &saved))
			require.True(t, saved.SourceIPs.Equal(ips))
			f.api.WithHandlersPaused(func() { f.db.Security.SourceIPs = redis.StringSlice("0.0.0.0/0") })
			read := resource.ReadResponse{State: resp.State}
			r.Read(ctx, resource.ReadRequest{State: resp.State}, &read)
			require.False(t, read.Diagnostics.HasError(), read.Diagnostics)
			require.Empty(t, read.State.Get(ctx, &saved))
			var observed []string
			require.Empty(t, saved.SourceIPs.ElementsAs(ctx, &observed, false))
			require.Equal(t, []string{"0.0.0.0/0"}, observed)
		})
	}
}

func TestProDatabaseUnrelatedUpdatePreservesSourceIPs(t *testing.T) {
	ctx := t.Context()
	f := newProDatabaseFixture()
	f.db.Security.SourceIPs = redis.StringSlice("10.9.0.0/16")
	before := existingDatabase()
	ips, diags := types.SetValueFrom(ctx, types.StringType, []string{"10.9.0.0/16"})
	require.Empty(t, diags)
	before.SourceIPs = ips
	plan := before
	plan.Name = types.StringValue("renamed")
	plan.SourceIPs = types.SetUnknown(types.StringType)
	req := resource.UpdateRequest{State: databaseState(t, before), Plan: pro.ProDatabaseTestPlan(t, plan)}
	resp := resource.UpdateResponse{State: req.State}
	f.resource(t).Update(ctx, req, &resp)
	require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
	require.Nil(t, f.snapshot().updated.SourceIP)
	var saved pro.ProDatabaseModel
	require.Empty(t, resp.State.Get(ctx, &saved))
	require.True(t, saved.SourceIPs.Equal(ips))
}

func TestProDatabaseUpdateRecoveryState(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		upgradeErr, putErr      error
		wantError, savedVersion string
		wantUpgrades            []string
	}{
		{"rejected upgrade can be retried", forbidden("upgrade rejected"), nil, "upgrade rejected", "7.4", []string{"8.2", "8.2"}},
		{"completed upgrade survives rejected rename", nil, forbidden("rename rejected"), "rename rejected", "8.2", []string{"8.2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			f := newProDatabaseFixture()
			f.updateErr, f.upgradeErr = tc.putErr, tc.upgradeErr
			r := f.resource(t)
			before := existingDatabase()
			before.RedisVersionActual = types.StringValue("7.4")
			plan := before
			plan.Name, plan.RedisVersion = types.StringValue("renamed"), types.StringValue("8.2")
			plan.RedisVersionActual = types.StringUnknown()
			req := resource.UpdateRequest{State: databaseState(t, before), Plan: pro.ProDatabaseTestPlan(t, plan)}
			resp := resource.UpdateResponse{State: req.State}
			r.Update(ctx, req, &resp)
			require.True(t, resp.Diagnostics.HasError())
			require.Contains(t, resp.Diagnostics.Errors()[0].Detail(), tc.wantError)
			require.True(t, resp.State.Raw.IsFullyKnown())
			var saved pro.ProDatabaseModel
			require.Empty(t, resp.State.Get(ctx, &saved))
			require.Equal(t, before.ID, saved.ID)
			require.Equal(t, before.Name, saved.Name)
			require.Equal(t, tc.savedVersion, saved.RedisVersion.ValueString())
			f.api.WithHandlersPaused(func() { f.upgradeErr, f.updateErr = nil, nil })
			req.State = resp.State
			retry := resource.UpdateResponse{State: resp.State}
			r.Update(ctx, req, &retry)
			require.False(t, retry.Diagnostics.HasError(), retry.Diagnostics)
			requests := f.snapshot()
			require.Equal(t, tc.wantUpgrades, requests.upgrades)
			require.Equal(t, "renamed", redis.StringValue(requests.updated.Name))
		})
	}
}

func TestProDatabaseReadRetriesOnlyAbsence(t *testing.T) {
	missing := testhelpers.NotFound()
	for _, tc := range []struct {
		name                     string
		reads, subscriptionReads []error
		tagsErr                  error
		success                  bool
		wantError                string
	}{
		{name: "temporarily missing then visible", reads: []error{missing, nil}, success: true},
		{name: "forbidden", reads: []error{forbidden("permission denied")}, wantError: "permission denied"},
		{name: "subscription lookup failed", reads: []error{nil}, subscriptionReads: []error{nil, forbidden("subscription denied")}, wantError: "subscription denied"},
		{name: "tags lookup failed", reads: []error{nil}, tagsErr: forbidden("tags denied"), wantError: "tags denied"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newProDatabaseFixture()
			f.reads, f.subscriptionReads, f.getTagsErr = tc.reads, tc.subscriptionReads, tc.tagsErr
			f.db.Security.SourceIPs = nil
			state := databaseState(t, existingDatabase())
			resp := resource.ReadResponse{State: state}
			f.resource(t).Read(t.Context(), resource.ReadRequest{State: state}, &resp)
			require.Equal(t, len(tc.reads), f.snapshot().gets)
			if tc.success {
				require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
				var saved pro.ProDatabaseModel
				require.Empty(t, resp.State.Get(t.Context(), &saved))
				require.Equal(t, "10/42", saved.ID.ValueString())
				require.Equal(t, int64(42), saved.DbID.ValueInt64())
				return
			}
			require.True(t, resp.Diagnostics.HasError())
			require.Contains(t, resp.Diagnostics.Errors()[0].Detail(), tc.wantError)
			require.True(t, resp.State.Raw.Equal(state.Raw))
		})
	}
}

func TestProDatabaseReadKeepsMissingState(t *testing.T) {
	// Expire between polling intervals so the timeout follows a completed 404.
	// https://go.dev/blog/synctest
	synctest.Test(t, func(t *testing.T) {
		f := newProDatabaseFixture()
		f.reads = []error{testhelpers.NotFound()}
		state := databaseState(t, existingDatabase())
		resp := resource.ReadResponse{State: state}
		ctx, cancel := context.WithTimeout(t.Context(), 10500*time.Microsecond)
		defer cancel()
		f.resource(t).Read(ctx, resource.ReadRequest{State: state}, &resp)
		require.True(t, resp.Diagnostics.HasError())
		require.Contains(t, resp.Diagnostics.Errors()[0].Detail(), "10/42 was not found")
		require.True(t, resp.State.Raw.Equal(state.Raw))
		require.Greater(t, f.snapshot().gets, 1)
	})
}

func TestProDatabaseDeleteVerifiesAbsence(t *testing.T) {
	missing := testhelpers.NotFound()
	for _, tc := range []struct {
		name                string
		reads               []error
		success, wantDelete bool
		wantError           string
	}{
		{name: "visible after task completion then missing", reads: []error{nil, nil, missing}, success: true, wantDelete: true},
		{name: "missing before delete", reads: []error{missing, missing}, wantError: "was not found"},
		{name: "two stale reads before delete", reads: []error{missing, missing, nil, nil, missing}, success: true, wantDelete: true},
		{name: "database visible after a stale 404", reads: []error{missing, nil, nil, missing}, success: true, wantDelete: true},
		{name: "GET forbidden after task completion", reads: []error{nil, forbidden("permission denied")}, wantDelete: true, wantError: "permission denied"},
		{name: "still visible at timeout", reads: []error{nil, nil}, wantDelete: true, wantError: "still visible after deletion"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := newProDatabaseFixture()
				f.reads = tc.reads
				state := databaseState(t, existingDatabase())
				var resp resource.DeleteResponse
				ctx, cancel := context.WithTimeout(t.Context(), 50500*time.Microsecond)
				defer cancel()
				f.resource(t).Delete(ctx, resource.DeleteRequest{State: state}, &resp)
				requests := f.snapshot()
				require.Equal(t, tc.wantDelete, requests.deleted)
				require.GreaterOrEqual(t, requests.gets, len(tc.reads))
				if tc.success {
					require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
					require.Equal(t, len(tc.reads), requests.gets)
					return
				}
				require.True(t, resp.Diagnostics.HasError())
				require.Contains(t, resp.Diagnostics.Errors()[0].Detail(), tc.wantError)
			})
		})
	}
}

func TestProDatabaseCreateErrors(t *testing.T) {
	for _, tc := range []struct {
		name              string
		subscriptionReads []error
		createErr         error
		status            string
		wantSummary       string
		wantState         bool
	}{
		{name: "subscription unavailable", subscriptionReads: []error{forbidden("denied")}, wantSummary: "Subscription not active"},
		{name: "create rejected", createErr: forbidden("denied"), wantSummary: "Failed to create database"},
		{name: "unexpected database status", status: "failed", wantSummary: "Database failed to become active", wantState: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newProDatabaseFixture()
			f.subscriptionReads, f.createErr = tc.subscriptionReads, tc.createErr
			if tc.status != "" {
				f.db.Status = redis.String(tc.status)
			}
			model := pro.ProDatabaseTestModel()
			plan := pro.ProDatabaseTestPlan(t, model)
			resp := resource.CreateResponse{State: tfsdk.State{Schema: plan.Schema}}
			f.resource(t).Create(t.Context(), resource.CreateRequest{Plan: plan}, &resp)
			require.True(t, resp.Diagnostics.HasError())
			require.Equal(t, tc.wantSummary, resp.Diagnostics.Errors()[0].Summary())
			if !tc.wantState {
				require.True(t, resp.State.Raw.IsNull())
				return
			}
			require.Contains(t, resp.Diagnostics.Errors()[0].Detail(), "last observed status")
			var saved pro.ProDatabaseModel
			require.Empty(t, resp.State.Get(t.Context(), &saved))
			require.Equal(t, "10/42", saved.ID.ValueString())
		})
	}
}

func TestProDatabaseUpdateErrors(t *testing.T) {
	for _, tc := range []struct {
		name         string
		passwordless bool
		putTagsErr   error
		wantError    string
	}{
		{name: "disabling passwordless mode requires a password", passwordless: true, wantError: "when disabling passwordless mode"},
		{name: "tags write failed", putTagsErr: forbidden("tags write denied"), wantError: "tags write denied"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newProDatabaseFixture()
			f.putTagsErr = tc.putTagsErr
			before := existingDatabase()
			before.EnablePasswordless = types.BoolValue(tc.passwordless)
			plan := before
			plan.EnablePasswordless = types.BoolValue(false)
			plan.Password = types.StringValue("")
			req := resource.UpdateRequest{State: databaseState(t, before), Plan: pro.ProDatabaseTestPlan(t, plan)}
			resp := resource.UpdateResponse{State: req.State}
			f.resource(t).Update(t.Context(), req, &resp)
			require.True(t, resp.Diagnostics.HasError())
			require.Contains(t, resp.Diagnostics.Errors()[0].Detail(), tc.wantError)
			require.True(t, resp.State.Raw.Equal(req.State.Raw))
		})
	}
}

func TestProDatabaseInvalidInputs(t *testing.T) {
	ctx := t.Context()
	model := existingDatabase()
	plan := pro.ProDatabaseTestPlan(t, model)
	var create resource.CreateResponse
	pro.NewProDatabaseResource().Create(ctx, resource.CreateRequest{Plan: plan}, &create)
	require.True(t, create.Diagnostics.HasError())
	require.Equal(t, "Unconfigured resource", create.Diagnostics.Errors()[0].Summary())

	r := newProDatabaseFixture().resource(t)
	model.SubscriptionID = types.Int64Null()
	create = resource.CreateResponse{}
	r.Create(ctx, resource.CreateRequest{Plan: pro.ProDatabaseTestPlan(t, model)}, &create)
	require.True(t, create.Diagnostics.HasError())
	require.Equal(t, "Missing subscription_id", create.Diagnostics.Errors()[0].Summary())
	model = existingDatabase()
	model.ID = types.StringValue("bad")
	state := databaseState(t, model)
	var deleted resource.DeleteResponse
	r.Delete(ctx, resource.DeleteRequest{State: state}, &deleted)
	require.True(t, deleted.Diagnostics.HasError())
	require.Equal(t, "Invalid resource ID", deleted.Diagnostics.Errors()[0].Summary())
	read := resource.ReadResponse{State: state}
	r.Read(ctx, resource.ReadRequest{State: state}, &read)
	require.True(t, read.Diagnostics.HasError())
	require.Equal(t, "Invalid resource ID", read.Diagnostics.Errors()[0].Summary())
	update := resource.UpdateResponse{State: state}
	r.Update(ctx, resource.UpdateRequest{State: state, Plan: plan}, &update)
	require.True(t, update.Diagnostics.HasError())
	require.Equal(t, "Invalid resource ID", update.Diagnostics.Errors()[0].Summary())
}
