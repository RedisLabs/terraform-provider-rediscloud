package pro

import (
	"context"
	"testing"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/RedisLabs/rediscloud-go-api/service/databases"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestProDatabasePlanFromSDKEmptyCollections(t *testing.T) {
	ctx := context.Background()
	config := ProDatabaseModel{
		RedisVersion:          types.StringValue("7.4"),
		Tags:                  types.MapNull(types.StringType),
		ClientTLSCertificates: types.ListNull(types.StringType),
		Modules:               nullModuleSet(),
	}
	prior := config
	prior.Tags = types.MapValueMust(types.StringType, map[string]attr.Value{})
	prior.ClientTLSCertificates = types.ListValueMust(types.StringType, []attr.Value{})
	emptyModules, diags := NewModuleSet(ctx, nil)
	require.False(t, diags.HasError())
	prior.Modules = emptyModules

	adjusted := adjustProDatabasePlan(ctx, config, config, prior, true)
	require.False(t, adjusted.Diagnostics.HasError())
	require.Empty(t, adjusted.RequiresReplace)
	require.True(t, adjusted.Plan.Tags.Equal(prior.Tags))
	require.True(t, adjusted.Plan.ClientTLSCertificates.Equal(prior.ClientTLSCertificates))

	prior.Tags = types.MapValueMust(types.StringType, map[string]attr.Value{"team": types.StringValue("redis")})
	prior.ClientTLSCertificates = types.ListValueMust(types.StringType, []attr.Value{types.StringValue("certificate")})
	prior.Modules, diags = NewModuleSet(ctx, []ModuleModel{{Name: types.StringValue("RedisBloom")}})
	require.False(t, diags.HasError())
	adjusted = adjustProDatabasePlan(ctx, config, config, prior, true)
	require.False(t, adjusted.Diagnostics.HasError())
	require.True(t, adjusted.Plan.Tags.IsNull())
	require.True(t, adjusted.Plan.ClientTLSCertificates.IsNull())
	require.Len(t, adjusted.RequiresReplace, 1)
	require.Equal(t, "modules", adjusted.RequiresReplace[0].String())
}

func TestProDatabaseReadRedis8SDKModules(t *testing.T) {
	ctx := t.Context()
	db := readyDatabase(42)
	db.RedisVersion = redis.String("8.2")
	db.Modules = []*databases.Module{{Name: redis.String("RediSearch")}}
	prior := testDatabasePlan()
	empty, diags := NewModuleSet(ctx, nil)
	require.False(t, diags.HasError())
	prior.Modules = empty
	refreshed, diags := applyProDatabaseRead(ctx, prior, db, nil, nil, false)
	require.False(t, diags.HasError(), diags)
	require.True(t, refreshed.Modules.IsNull(), "SDKv2 stored omitted modules as a known empty set")

	configured, diags := NewModuleSet(ctx, []ModuleModel{{Name: types.StringValue("RedisBloom")}})
	require.False(t, diags.HasError())
	prior.Modules = configured
	refreshed, diags = applyProDatabaseRead(ctx, prior, db, nil, nil, false)
	require.False(t, diags.HasError(), diags)
	require.True(t, refreshed.Modules.Equal(configured))
}

func TestProDatabaseReadCoalescesDuplicateSetElements(t *testing.T) {
	ctx := t.Context()
	db := readyDatabase(42)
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

	state, diags := applyProDatabaseRead(ctx, testDatabasePlan(), db, nil, nil, false)
	require.False(t, diags.HasError(), diags)
	alerts, diags := state.Alert.AsModels(ctx)
	require.False(t, diags.HasError(), diags)
	modules, diags := state.Modules.AsModels(ctx)
	require.False(t, diags.HasError(), diags)
	require.ElementsMatch(t, []AlertModel{
		{Name: types.StringValue("dataset-size"), Value: types.Int64Value(80)},
		{Name: types.StringValue("dataset-size"), Value: types.Int64Value(90)},
	}, alerts)
	require.ElementsMatch(t, []ModuleModel{
		{Name: types.StringValue("RedisJSON")},
		{Name: types.StringValue("RedisBloom")},
	}, modules)
}
