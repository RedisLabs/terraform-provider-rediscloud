package pro

import (
	"context"
	"testing"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/RedisLabs/rediscloud-go-api/service/databases"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/customtypes"
)

func TestProDatabasePlanFromSDKEmptyCollections(t *testing.T) {
	ctx := context.Background()
	config := testDatabasePlan()
	prior := config
	prior.Tags = types.MapValueMust(types.StringType, map[string]attr.Value{})
	prior.ClientTLSCertificates = types.ListValueMust(types.StringType, []attr.Value{})
	emptyModules, diags := customtypes.NewDatabaseModuleSet(ctx, []customtypes.DatabaseModuleModel{})
	require.False(t, diags.HasError())
	prior.Modules = emptyModules

	result, adjusted := modifyDatabasePlan(t, config, config, prior)
	require.False(t, adjusted.Diagnostics.HasError())
	require.Empty(t, adjusted.RequiresReplace)
	require.True(t, result.Tags.Equal(prior.Tags))
	require.True(t, result.ClientTLSCertificates.Equal(prior.ClientTLSCertificates))

	prior.Tags = types.MapValueMust(types.StringType, map[string]attr.Value{"team": types.StringValue("redis")})
	prior.ClientTLSCertificates = types.ListValueMust(types.StringType, []attr.Value{types.StringValue("certificate")})
	prior.Modules, diags = customtypes.NewDatabaseModuleSet(ctx, []customtypes.DatabaseModuleModel{{Name: types.StringValue("RedisBloom")}})
	require.False(t, diags.HasError())
	result, adjusted = modifyDatabasePlan(t, config, config, prior)
	require.False(t, adjusted.Diagnostics.HasError())
	require.True(t, result.Tags.IsNull())
	require.True(t, result.ClientTLSCertificates.IsNull())
	require.Len(t, adjusted.RequiresReplace, 1)
	require.Equal(t, "modules", adjusted.RequiresReplace[0].String())
}

func TestProDatabaseReadRedis8SDKModules(t *testing.T) {
	ctx := t.Context()
	db := ReadyProDatabase(42)
	db.RedisVersion = redis.String("8.2")
	db.Modules = []*databases.Module{{Name: redis.String("RediSearch")}}
	prior := testDatabasePlan()
	empty, diags := customtypes.NewDatabaseModuleSet(ctx, []customtypes.DatabaseModuleModel{})
	require.False(t, diags.HasError())
	for _, stored := range []customtypes.DatabaseModuleSetValue{customtypes.DatabaseModuleSetNull(), empty} {
		prior.Modules = stored
		refreshed, diags := applyProDatabaseRead(ctx, prior, db, nil, nil)
		require.False(t, diags.HasError(), diags)
		require.True(t, refreshed.Modules.Equal(empty), "the first Redis 8 refresh must keep omitted bundled modules as a known empty set")
	}

	configured, diags := customtypes.NewDatabaseModuleSet(ctx, []customtypes.DatabaseModuleModel{{Name: types.StringValue("RedisBloom")}})
	require.False(t, diags.HasError())
	prior.Modules = configured
	refreshed, diags := applyProDatabaseRead(ctx, prior, db, nil, nil)
	require.False(t, diags.HasError(), diags)
	require.True(t, refreshed.Modules.Equal(configured))
}

func TestProDatabaseReadCoalescesDuplicateSetElements(t *testing.T) {
	ctx := t.Context()
	db := ReadyProDatabase(42)
	db.RedisVersion = redis.String("7.4")
	db.Alerts = []*databases.Alert{
		{Name: redis.String("dataset-size"), Value: redis.Int(80)},
		{Name: redis.String("dataset-size"), Value: redis.Int(90)},
		{Name: redis.String("dataset-size"), Value: redis.Int(80)},
	}
	db.Modules = []*databases.Module{
		{Name: redis.String("RedisJSON")},
		{Name: redis.String("RedisBloom")},
		{Name: redis.String("RedisJSON")},
	}

	state, diags := applyProDatabaseRead(ctx, testDatabasePlan(), db, nil, nil)
	require.False(t, diags.HasError(), diags)
	alerts, diags := state.Alert.AsModels(ctx)
	require.False(t, diags.HasError(), diags)
	modules, diags := state.Modules.AsModels(ctx)
	require.False(t, diags.HasError(), diags)
	require.ElementsMatch(t, []customtypes.DatabaseAlertModel{
		{Name: types.StringValue("dataset-size"), Value: types.Int64Value(80)},
		{Name: types.StringValue("dataset-size"), Value: types.Int64Value(90)},
	}, alerts)
	require.ElementsMatch(t, []customtypes.DatabaseModuleModel{
		{Name: types.StringValue("RedisJSON")},
		{Name: types.StringValue("RedisBloom")},
	}, modules)
}
