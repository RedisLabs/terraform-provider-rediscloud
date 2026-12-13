package pro

import (
	"context"
	"testing"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/RedisLabs/rediscloud-go-api/service/databases"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/customtypes"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/customvalidators"
)

func TestProDatabaseSchemaMatchesModel(t *testing.T) {
	ctx := context.Background()
	proResource := NewProDatabaseResource()
	var response resource.SchemaResponse
	proResource.Schema(ctx, resource.SchemaRequest{}, &response)
	require.False(t, response.Diagnostics.HasError())

	model := ProDatabaseModel{
		ClientTLSCertificates: types.ListNull(types.StringType),
		ReplicaOf:             types.SetNull(types.StringType),
		SourceIPs:             types.SetNull(types.StringType),
		HashingPolicy:         types.ListNull(types.StringType),
		Tags:                  types.MapNull(types.StringType),
		Timeouts: timeouts.Value{Object: types.ObjectNull(map[string]attr.Type{
			"create": types.StringType,
			"read":   types.StringType,
			"update": types.StringType,
			"delete": types.StringType,
		})},
	}
	modelType := types.ObjectType{AttrTypes: customtypes.AttrTypesOf(model)}
	assert.Equal(t, modelType, response.Schema.Type())

	alertBlock := response.Schema.Blocks["alert"].(schema.SetNestedBlock)
	assert.True(t, alertBlock.CustomType.(customtypes.DatabaseAlertSetType).ElementType().Equal(alertBlock.NestedObject.Type()))
	assert.Empty(t, alertBlock.NestedObject.Blocks)

	modulesAttribute := response.Schema.Attributes["modules"].(schema.SetAttribute)
	assert.True(t, modulesAttribute.CustomType.(customtypes.DatabaseModuleSetType).ElementType().Equal(modulesAttribute.ElementType))
	_, modulesIsBlock := response.Schema.Blocks["modules"]
	assert.False(t, modulesIsBlock)

	backupBlock := response.Schema.Blocks["remote_backup"].(schema.ListNestedBlock)
	assert.True(t, backupBlock.CustomType.(customtypes.RemoteBackupListType).ElementType().Equal(backupBlock.NestedObject.Type()))
	assert.Empty(t, backupBlock.NestedObject.Blocks)

	protocol := response.Schema.Attributes["protocol"].(schema.StringAttribute)
	assert.False(t, protocol.PlanModifiers == nil)
	subscription := response.Schema.Attributes["subscription_id"].(schema.Int64Attribute)
	assert.NotEmpty(t, subscription.PlanModifiers)
}

func TestAlertAndModuleAndBackupTypes(t *testing.T) {
	ctx := context.Background()

	alerts, diags := customtypes.NewDatabaseAlertSet(ctx, []customtypes.DatabaseAlertModel{{
		Name:  types.StringValue("dataset-size"),
		Value: types.Int64Value(80),
	}})
	require.False(t, diags.HasError())
	assert.True(t, customtypes.NewDatabaseAlertSetType().Equal(customtypes.NewDatabaseAlertSetType()))
	assert.False(t, customtypes.NewDatabaseAlertSetType().Equal(types.StringType))
	assert.True(t, alerts.Equal(alerts))
	assert.False(t, alerts.Equal(types.StringValue("nope")))

	tfValue, err := alerts.ToTerraformValue(ctx)
	require.NoError(t, err)
	converted, err := customtypes.NewDatabaseAlertSetType().ValueFromTerraform(ctx, tfValue)
	require.NoError(t, err)
	roundTrip := converted.(customtypes.DatabaseAlertSetValue)
	models, modelDiags := roundTrip.AsModels(ctx)
	require.False(t, modelDiags.HasError())
	require.Len(t, models, 1)
	assert.Equal(t, "dataset-size", models[0].Name.ValueString())
	assert.EqualValues(t, 80, models[0].Value.ValueInt64())

	nullAlerts := customtypes.DatabaseAlertSetNull()
	assert.True(t, nullAlerts.IsNull())
	nullTF, err := nullAlerts.ToTerraformValue(ctx)
	require.NoError(t, err)
	assert.True(t, nullTF.IsNull())
	unknownAlerts := customtypes.DatabaseAlertSetValue{SetValue: types.SetUnknown(customtypes.NewDatabaseAlertSetType().ElementType())}
	assert.True(t, unknownAlerts.IsUnknown())
	_, err = customtypes.NewDatabaseAlertSetType().ValueFromTerraform(ctx, tftypes.NewValue(tftypes.String, "bad"))
	require.Error(t, err)

	emptyAlerts, diags := customtypes.NewDatabaseAlertSet(ctx, []customtypes.DatabaseAlertModel{})
	require.False(t, diags.HasError())
	assert.False(t, emptyAlerts.IsNull())
	assert.Zero(t, len(emptyAlerts.Elements()))

	modules, diags := customtypes.NewDatabaseModuleSet(ctx, []customtypes.DatabaseModuleModel{})
	require.False(t, diags.HasError())
	assert.True(t, customtypes.NewDatabaseModuleSetType().Equal(modules.Type(ctx)))
	assert.False(t, customtypes.NewDatabaseModuleSetType().Equal(types.StringType))
	nullModules := customtypes.DatabaseModuleSetNull()
	nullModuleTF, err := nullModules.ToTerraformValue(ctx)
	require.NoError(t, err)
	assert.True(t, nullModuleTF.IsNull())
	_, err = customtypes.NewDatabaseModuleSetType().ValueFromTerraform(ctx, tftypes.NewValue(tftypes.String, "bad"))
	require.Error(t, err)

	backups, diags := customtypes.NewRemoteBackupList(ctx, []customtypes.RemoteBackupModel{{
		Interval:    types.StringValue("every-24-hours"),
		TimeUTC:     types.StringValue(""),
		StorageType: types.StringValue("s3"),
		StoragePath: types.StringValue("s3://bucket"),
	}})
	require.False(t, diags.HasError())
	assert.True(t, customtypes.NewRemoteBackupListType().Equal(backups.Type(ctx)))
	assert.False(t, backups.Equal(types.StringNull()))
	backupModels, backupDiags := backups.AsModels(ctx)
	require.False(t, backupDiags.HasError())
	require.Len(t, backupModels, 1)
	assert.Equal(t, "", backupModels[0].TimeUTC.ValueString())
	nullBackups := customtypes.RemoteBackupListNull()
	nullBackupTF, err := nullBackups.ToTerraformValue(ctx)
	require.NoError(t, err)
	assert.True(t, nullBackupTF.IsNull())
	_, err = customtypes.NewRemoteBackupListType().ValueFromTerraform(ctx, tftypes.NewValue(tftypes.String, "bad"))
	require.Error(t, err)
	emptyBackups, diags := customtypes.NewRemoteBackupList(ctx, nil)
	require.False(t, diags.HasError())
	assert.Zero(t, len(emptyBackups.Elements()))
}

func TestToDatabaseId(t *testing.T) {
	subID, dbID, err := ToDatabaseId("15/42")
	require.NoError(t, err)
	assert.Equal(t, 15, subID)
	assert.Equal(t, 42, dbID)

	subID, dbID, err = ToDatabaseId("7")
	require.NoError(t, err)
	assert.Equal(t, 0, subID)
	assert.Equal(t, 7, dbID)

	_, _, err = ToDatabaseId("1/2/3")
	require.Error(t, err)
	_, _, err = ToDatabaseId("nope")
	require.Error(t, err)
	_, _, err = ToDatabaseId("1/nope")
	require.Error(t, err)
}

func TestSourceIPDefaults(t *testing.T) {
	assert.True(t, isDefaultSourceIPStrings(nil))
	assert.True(t, isDefaultSourceIPStrings([]string{"0.0.0.0/0"}))
	assert.True(t, isDefaultSourceIPStrings([]string{"192.168.0.0/16", "10.0.0.0/8", "100.64.0.0/10", "172.16.0.0/12"}))
	assert.False(t, isDefaultSourceIPStrings([]string{"203.0.113.0/24"}))

	ips, needsDefault := resolveReadSourceIPs([]string{"0.0.0.0/0"}, []string{"203.0.113.0/24"})
	assert.False(t, needsDefault)
	assert.Equal(t, []string{"203.0.113.0/24"}, ips)

	_, needsDefault = resolveReadSourceIPs(nil, nil)
	assert.True(t, needsDefault)
	assert.Equal(t, []string{"0.0.0.0/0"}, defaultSourceIPsForAccess(nil))
	assert.Equal(t, defaultPrivateIPRanges, defaultSourceIPsForAccess(redis.Bool(false)))
}

func TestBackupAndHashingAndCertificates(t *testing.T) {
	ctx := context.Background()
	assert.True(t, customtypes.BackupTimesEquivalent("every-12-hours", "02:15", "14:15"))
	assert.False(t, customtypes.BackupTimesEquivalent("every-24-hours", "02:15", "14:15"))
	assert.False(t, customtypes.BackupTimesEquivalent("every-12-hours", "bad", "14:15"))
	assert.Contains(t, remoteBackupIntervalError(), "unexpected value at remote_backup.0.time_utc")

	hashing, diags := HashingPolicyFromAPI(ctx, []*databases.RegexRule{
		{Ordinal: 0, Pattern: ".*\\{(?<tag>.*)\\}.*"},
		{Ordinal: 1, Pattern: "(?<tag>.*)"},
	})
	require.False(t, diags.HasError())
	assert.Zero(t, len(hashing.Elements()))

	custom, diags := HashingPolicyFromAPI(ctx, []*databases.RegexRule{{Ordinal: 0, Pattern: "custom"}})
	require.False(t, diags.HasError())
	var patterns []string
	require.False(t, custom.ElementsAs(ctx, &patterns, false).HasError())
	assert.Equal(t, []string{"custom"}, patterns)

	absent, diags := customtypes.RemoteBackupFromAPI(ctx, nil, "", customtypes.RemoteBackupListNull())
	require.False(t, diags.HasError())
	assert.True(t, absent.IsNull())

	prior, diags := customtypes.NewRemoteBackupList(ctx, []customtypes.RemoteBackupModel{{
		Interval:    types.StringValue("every-12-hours"),
		TimeUTC:     types.StringValue("14:00"),
		StorageType: types.StringValue("s3"),
		StoragePath: types.StringValue("s3://bucket"),
	}})
	require.False(t, diags.HasError())
	shifted, diags := customtypes.RemoteBackupFromAPI(ctx, &databases.Backup{
		Enabled:     redis.Bool(true),
		Interval:    redis.String("every-12-hours"),
		TimeUTC:     redis.String("02:00"),
		Destination: redis.String("s3://bucket"),
	}, "", prior)
	require.False(t, diags.HasError())
	shiftedModels, modelDiags := shifted.AsModels(ctx)
	require.False(t, modelDiags.HasError())
	assert.Equal(t, "14:00", shiftedModels[0].TimeUTC.ValueString())
	assert.Equal(t, "s3", shiftedModels[0].StorageType.ValueString())

	disabled, diags := customtypes.RemoteBackupFromAPI(ctx, &databases.Backup{Enabled: redis.Bool(false)}, "", prior)
	require.False(t, diags.HasError())
	assert.Zero(t, len(disabled.Elements()))

	config, diags := backupConfigForRequest(ctx, customtypes.RemoteBackupListNull(), types.StringValue(""))
	require.False(t, diags.HasError())
	assert.Nil(t, config)
	config, diags = backupConfigForRequest(ctx, customtypes.RemoteBackupListNull(), types.StringNull())
	require.False(t, diags.HasError())
	require.NotNil(t, config)
	assert.False(t, redis.BoolValue(config.Active))
	config, diags = backupConfigForRequest(ctx, prior, types.StringValue(""))
	require.False(t, diags.HasError())
	assert.Equal(t, "14:00", redis.StringValue(config.TimeUTC))

	certs, diags := applyCertificateHints(true, types.StringValue(""), types.ListNull(types.StringType))
	require.False(t, diags.HasError())
	var hint []string
	require.False(t, certs.tlsCertificates.ElementsAs(ctx, &hint, false).HasError())
	assert.Equal(t, []string{"Unknown certificate"}, hint)

	cleared, diags := applyCertificateHints(false, types.StringValue("cert"), types.ListNull(types.StringType))
	require.False(t, diags.HasError())
	assert.Equal(t, "", cleared.sslCertificate.ValueString())
	assert.Zero(t, len(cleared.tlsCertificates.Elements()))
}

func TestProDatabaseImportRejectsIncompleteIDs(t *testing.T) {
	schema := databaseSchema(t)
	for _, id := range []string{"42", "/42", "10/", "", "10/42/7", "bad/42", "10/bad"} {
		resp := resource.ImportStateResponse{State: emptyState(schema)}
		(&proDatabaseResource{}).ImportState(t.Context(), resource.ImportStateRequest{ID: id}, &resp)
		require.True(t, resp.Diagnostics.HasError(), "import %q", id)
		require.True(t, resp.State.Raw.Equal(emptyState(schema).Raw))
	}
}

func modifyDatabasePlan(t *testing.T, config, plan, state ProDatabaseModel) (ProDatabaseModel, resource.ModifyPlanResponse) {
	t.Helper()
	schema := databaseSchema(t)
	req := resource.ModifyPlanRequest{
		Config: tfsdk.Config{Schema: schema, Raw: mustPlan(t, schema, config).Raw},
		Plan:   mustPlan(t, schema, plan),
		State:  tfsdk.State{Schema: schema, Raw: mustPlan(t, schema, state).Raw},
	}
	resp := resource.ModifyPlanResponse{Plan: req.Plan}
	(&proDatabaseResource{}).ModifyPlan(t.Context(), req, &resp)
	var result ProDatabaseModel
	diags := resp.Plan.Get(t.Context(), &result)
	require.False(t, diags.HasError(), diags)
	return result, resp
}

func TestProDatabaseModifyPlan(t *testing.T) {
	ctx := context.Background()
	stateModules, diags := customtypes.NewDatabaseModuleSet(ctx, []customtypes.DatabaseModuleModel{{Name: types.StringValue("RedisBloom")}})
	require.False(t, diags.HasError())
	configModules, diags := customtypes.NewDatabaseModuleSet(ctx, []customtypes.DatabaseModuleModel{{Name: types.StringValue("RedisJSON")}})
	require.False(t, diags.HasError())

	state := testDatabasePlan()
	state.RedisVersion = types.StringValue("8.4")
	state.RedisVersionActual = types.StringValue("8.6")
	state.Modules = stateModules
	state.Password = types.StringValue("secret")
	config := state
	config.RedisVersion = types.StringValue("8.2")
	config.Modules = configModules
	plan := config

	result, adjusted := modifyDatabasePlan(t, config, plan, state)
	require.False(t, adjusted.Diagnostics.HasError())
	assert.Equal(t, "8.4", result.RedisVersion.ValueString())
	assert.True(t, result.Modules.Equal(configModules))
	assert.Empty(t, adjusted.RequiresReplace)

	state.RedisVersion = types.StringValue("7.2")
	state.RedisVersionActual = types.StringValue("7.2")
	config.RedisVersion = types.StringValue("7.4")
	plan = config
	plan.Modules = configModules
	result, adjusted = modifyDatabasePlan(t, config, plan, state)
	require.False(t, adjusted.Diagnostics.HasError())
	assert.Equal(t, "7.4", result.RedisVersion.ValueString())
	require.Len(t, adjusted.RequiresReplace, 1)
	assert.True(t, adjusted.RequiresReplace[0].Equal(path.Root("modules")))

	config.EnablePasswordless = types.BoolValue(true)
	config.Password = types.StringValue("secret")
	plan = config
	_, adjusted = modifyDatabasePlan(t, config, plan, state)
	assert.True(t, adjusted.Diagnostics.HasError())

	config.EnablePasswordless = types.BoolNull()
	config.Password = types.StringValue("secret")
	plan = config
	plan.EnablePasswordless = types.BoolValue(true)
	_, adjusted = modifyDatabasePlan(t, config, plan, state)
	require.True(t, adjusted.Diagnostics.HasError())
	assert.Contains(t, adjusted.Diagnostics.Errors()[0].Detail(), "cannot be true when \"password\" is set")

	config.Password = types.StringNull()
	config.EnablePasswordless = types.BoolValue(false)
	config.RemoteBackup, diags = customtypes.NewRemoteBackupList(ctx, []customtypes.RemoteBackupModel{{
		Interval:    types.StringValue("every-6-hours"),
		TimeUTC:     types.StringValue("16:00"),
		StorageType: types.StringValue("s3"),
		StoragePath: types.StringValue("s3://bucket"),
	}})
	require.False(t, diags.HasError())
	plan = config
	_, adjusted = modifyDatabasePlan(t, config, plan, state)
	assert.True(t, adjusted.Diagnostics.HasError())
	assert.Contains(t, adjusted.Diagnostics.Errors()[0].Detail(), "remote_backup.0.time_utc")

	assert.True(t, shouldUpgradeRedisVersion(types.StringValue("7.2"), types.StringValue("7.4"), types.StringValue("7.2")))
	assert.False(t, shouldUpgradeRedisVersion(types.StringValue("7.2"), types.StringValue("7.4"), types.StringValue("7.4")))
	assert.False(t, shouldUpgradeRedisVersion(types.StringValue(""), types.StringValue("7.4"), types.StringValue("7.2")))
	assert.Contains(t, observedStatusDetail(redis.String("active"), assert.AnError), "last observed status active:")
}

func TestApplyProDatabaseReadPreservesContracts(t *testing.T) {
	ctx := context.Background()
	modules, diags := customtypes.NewDatabaseModuleSet(ctx, []customtypes.DatabaseModuleModel{{Name: types.StringValue("RedisBloom")}})
	require.False(t, diags.HasError())
	prior := ProDatabaseModel{
		RedisVersion:                     types.StringValue("8.2"),
		MemoryLimitInGB:                  types.Float64Null(),
		DatasetSizeInGB:                  types.Float64Value(1),
		Password:                         types.StringValue("configured"),
		AverageItemSizeInBytes:           types.Int64Value(0),
		ExternalEndpointForOSSClusterAPI: types.BoolValue(false),
		Modules:                          modules,
		Alert:                            customtypes.DatabaseAlertSetNull(),
		SourceIPs:                        types.SetNull(types.StringType),
		ClientSSLCertificate:             types.StringValue(""),
		ClientTLSCertificates:            types.ListNull(types.StringType),
		PeriodicBackupPath:               types.StringValue(""),
		RemoteBackup:                     customtypes.RemoteBackupListNull(),
		Tags:                             types.MapNull(types.StringType),
		ReplicaOf:                        types.SetNull(types.StringType),
		QueryPerformanceFactor:           types.StringNull(),
		RamPercentage:                    types.Int64Null(),
	}
	db := &databases.Database{
		ID:                    redis.Int(9),
		Name:                  redis.String("example"),
		Protocol:              redis.String("redis"),
		RedisVersion:          redis.String("8.6"),
		RespVersion:           redis.String("resp3"),
		DataPersistence:       redis.String("none"),
		DataEvictionPolicy:    redis.String("volatile-lru"),
		Replication:           redis.Bool(true),
		SupportOSSClusterAPI:  redis.Bool(false),
		ThroughputMeasurement: &databases.Throughput{By: redis.String("operations-per-second"), Value: redis.Int(1000)},
		DatasetSizeInGB:       redis.Float64(1),
		MemoryLimitInGB:       redis.Float64(2),
		PublicEndpoint:        redis.String(""),
		PrivateEndpoint:       redis.String("redis://private"),
		Modules:               []*databases.Module{{Name: redis.String("RediSearch")}},
		Security: &databases.Security{
			Password:          redis.String(""),
			SourceIPs:         []*string{redis.String("0.0.0.0/0")},
			EnableTls:         redis.Bool(false),
			EnableDefaultUser: redis.Bool(true),
		},
		Clustering: &databases.Clustering{RegexRules: []*databases.RegexRule{
			{Ordinal: 0, Pattern: ".*\\{(?<tag>.*)\\}.*"},
			{Ordinal: 1, Pattern: "(?<tag>.*)"},
		}},
	}

	updated, diags := applyProDatabaseRead(ctx, prior, db, redis.Bool(true), map[string]string{"market": "emea"}, true)
	require.False(t, diags.HasError())
	assert.Equal(t, "8.2", updated.RedisVersion.ValueString())
	assert.Equal(t, "8.6", updated.RedisVersionActual.ValueString())
	readModules, moduleDiags := updated.Modules.AsModels(ctx)
	require.False(t, moduleDiags.HasError())
	require.Len(t, readModules, 1)
	assert.Equal(t, "RedisBloom", readModules[0].Name.ValueString())
	assert.Equal(t, "", updated.Password.ValueString())
	assert.True(t, updated.EnablePasswordless.ValueBool())
	assert.True(t, updated.MemoryLimitInGB.IsNull())
	assert.Equal(t, 1.0, updated.DatasetSizeInGB.ValueFloat64())
	assert.Equal(t, "", updated.PublicEndpoint.ValueString())
	assert.Equal(t, int64(0), updated.AverageItemSizeInBytes.ValueInt64())
	assert.True(t, updated.ClientTLSCertificates.IsNull())
	assert.Zero(t, len(updated.HashingPolicy.Elements()))
	var source []string
	require.False(t, updated.SourceIPs.ElementsAs(ctx, &source, false).HasError())
	assert.Equal(t, []string{"0.0.0.0/0"}, source)
	assert.Equal(t, "emea", mapValue(t, updated.Tags, "market"))

	prior.RedisVersion = types.StringNull()
	prior.Modules = customtypes.DatabaseModuleSetNull()
	prior.DatasetSizeInGB = types.Float64Null()
	db.RedisVersion = redis.String("7.4")
	db.Modules = nil
	db.Security.Password = redis.String("generated")
	updated, diags = applyProDatabaseRead(ctx, prior, db, nil, nil, false)
	require.False(t, diags.HasError())
	assert.Equal(t, "7.4", updated.RedisVersion.ValueString())
	assert.Equal(t, "generated", updated.Password.ValueString())
	assert.False(t, updated.EnablePasswordless.ValueBool())
	assert.True(t, updated.Modules.IsNull())
}

func ProDatabaseTestModel() ProDatabaseModel {
	return testDatabasePlan()
}

func ProDatabaseTestPlan(t *testing.T, model ProDatabaseModel) tfsdk.Plan {
	t.Helper()
	return mustPlan(t, databaseSchema(t), model)
}

func testDatabasePlan() ProDatabaseModel {
	return ProDatabaseModel{
		SubscriptionID:                   types.Int64Value(10),
		Name:                             types.StringValue("example"),
		Protocol:                         types.StringValue("redis"),
		DatasetSizeInGB:                  types.Float64Value(1),
		MemoryLimitInGB:                  types.Float64Null(),
		SupportOSSClusterAPI:             types.BoolValue(false),
		DataPersistence:                  types.StringValue("none"),
		DataEviction:                     types.StringValue("volatile-lru"),
		Replication:                      types.BoolValue(true),
		ThroughputMeasurementBy:          types.StringValue("operations-per-second"),
		ThroughputMeasurementValue:       types.Int64Value(1000),
		AverageItemSizeInBytes:           types.Int64Value(0),
		Password:                         types.StringNull(),
		EnablePasswordless:               types.BoolValue(false),
		ExternalEndpointForOSSClusterAPI: types.BoolValue(false),
		EnableTLS:                        types.BoolValue(false),
		EnableDefaultUser:                types.BoolValue(true),
		AutoMinorVersionUpgrade:          types.BoolValue(true),
		ClientSSLCertificate:             types.StringValue(""),
		ClientTLSCertificates:            types.ListNull(types.StringType),
		PeriodicBackupPath:               types.StringValue(""),
		ReplicaOf:                        types.SetNull(types.StringType),
		Alert:                            customtypes.DatabaseAlertSetNull(),
		Modules:                          customtypes.DatabaseModuleSetNull(),
		SourceIPs:                        types.SetNull(types.StringType),
		HashingPolicy:                    types.ListNull(types.StringType),
		RemoteBackup:                     customtypes.RemoteBackupListNull(),
		Tags:                             types.MapNull(types.StringType),
		RedisVersion:                     types.StringValue("7.4"),
		Port:                             types.Int64Null(),
		RamPercentage:                    types.Int64Null(),
		QueryPerformanceFactor:           types.StringNull(),
		RespVersion:                      types.StringNull(),
	}
}

func mapValue(t *testing.T, value types.Map, key string) string {
	t.Helper()
	var tags map[string]string
	require.False(t, value.ElementsAs(context.Background(), &tags, false).HasError())
	return tags[key]
}

func TestProDatabaseResourceMethods(t *testing.T) {
	ctx := context.Background()
	schemaResponse := databaseSchema(t)
	resourceUnderTest := &proDatabaseResource{}

	var metadata resource.MetadataResponse
	resourceUnderTest.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "rediscloud"}, &metadata)
	assert.Equal(t, "rediscloud_subscription_database", metadata.TypeName)

	var emptyConfigure resource.ConfigureResponse
	resourceUnderTest.Configure(ctx, resource.ConfigureRequest{}, &emptyConfigure)
	assert.False(t, emptyConfigure.Diagnostics.HasError())

	var badConfigure resource.ConfigureResponse
	(&proDatabaseResource{}).Configure(ctx, resource.ConfigureRequest{ProviderData: "nope"}, &badConfigure)
	assert.True(t, badConfigure.Diagnostics.HasError())

	configured := &proDatabaseResource{}
	var goodConfigure resource.ConfigureResponse
	configured.Configure(ctx, resource.ConfigureRequest{ProviderData: &client.ApiClient{}}, &goodConfigure)
	require.False(t, goodConfigure.Diagnostics.HasError())
	assert.NotNil(t, configured.client)

	plan := mustPlan(t, schemaResponse, testDatabasePlan())
	modify := resource.ModifyPlanResponse{Plan: plan}
	resourceUnderTest.ModifyPlan(ctx, resource.ModifyPlanRequest{
		Plan:   plan,
		Config: tfsdk.Config{Schema: schemaResponse, Raw: plan.Raw},
	}, &modify)
	require.False(t, modify.Diagnostics.HasError(), modify.Diagnostics)

	nullPlan := tfsdk.Plan{Schema: schemaResponse, Raw: tftypes.NewValue(schemaResponse.Type().TerraformType(ctx), nil)}
	nullModify := resource.ModifyPlanResponse{Plan: nullPlan}
	resourceUnderTest.ModifyPlan(ctx, resource.ModifyPlanRequest{Plan: nullPlan}, &nullModify)
	assert.False(t, nullModify.Diagnostics.HasError())

	imported := resource.ImportStateResponse{State: emptyState(schemaResponse)}
	resourceUnderTest.ImportState(ctx, resource.ImportStateRequest{ID: "10/42"}, &imported)
	require.False(t, imported.Diagnostics.HasError(), imported.Diagnostics)
	var importedModel ProDatabaseModel
	require.False(t, imported.State.Get(ctx, &importedModel).HasError())
	assert.Equal(t, "10/42", importedModel.ID.ValueString())
	assert.Equal(t, int64(10), importedModel.SubscriptionID.ValueInt64())
	assert.Equal(t, int64(42), importedModel.DbID.ValueInt64())
	rejected := resource.ImportStateResponse{State: emptyState(schemaResponse)}
	resourceUnderTest.ImportState(ctx, resource.ImportStateRequest{ID: "nope"}, &rejected)
	assert.True(t, rejected.Diagnostics.HasError())

}

func TestProDatabaseUnknownVersion(t *testing.T) {
	assert.Equal(t, "", configuredRedisVersion(ProDatabaseModel{}, ProDatabaseModel{}, false))
	assert.False(t, ShouldSuppressModuleDiffsForRedis8(""))
	assert.False(t, ShouldSuppressModuleDiffsForRedis8("latest"))
	assert.False(t, ShouldWarnRedis8Modules("latest", true))
}

func TestProDatabaseValidatorsAndRequests(t *testing.T) {
	ctx := context.Background()
	assert.Contains(t, customvalidators.Time{}.Description(ctx), "HH:MM")
	assert.Equal(t, customvalidators.Time{}.Description(ctx), customvalidators.Time{}.MarkdownDescription(ctx))

	valid := validator.StringResponse{}
	customvalidators.Time{}.ValidateString(ctx, validator.StringRequest{ConfigValue: types.StringValue("16:05")}, &valid)
	assert.False(t, valid.Diagnostics.HasError())
	customvalidators.Time{}.ValidateString(ctx, validator.StringRequest{ConfigValue: types.StringNull()}, &valid)
	invalid := validator.StringResponse{}
	customvalidators.Time{}.ValidateString(ctx, validator.StringRequest{Path: path.Root("time_utc"), ConfigValue: types.StringValue("25:99")}, &invalid)
	assert.True(t, invalid.Diagnostics.HasError())

	assert.Contains(t, customvalidators.CIDR{}.Description(ctx), "CIDR")
	assert.Equal(t, customvalidators.CIDR{}.Description(ctx), customvalidators.CIDR{}.MarkdownDescription(ctx))
	cidrOK := validator.StringResponse{}
	customvalidators.CIDR{}.ValidateString(ctx, validator.StringRequest{ConfigValue: types.StringValue("203.0.113.0/24")}, &cidrOK)
	assert.False(t, cidrOK.Diagnostics.HasError())
	cidrBad := validator.StringResponse{}
	customvalidators.CIDR{}.ValidateString(ctx, validator.StringRequest{ConfigValue: types.StringValue("not-a-cidr")}, &cidrBad)
	assert.True(t, cidrBad.Diagnostics.HasError())
	customvalidators.CIDR{}.ValidateString(ctx, validator.StringRequest{ConfigValue: types.StringUnknown()}, &cidrOK)

	assert.Contains(t, redisURLValidator{}.Description(ctx), "redis://")
	assert.Equal(t, redisURLValidator{}.Description(ctx), redisURLValidator{}.MarkdownDescription(ctx))
	urlOK := validator.StringResponse{}
	redisURLValidator{}.ValidateString(ctx, validator.StringRequest{ConfigValue: types.StringValue("redis://host:6379")}, &urlOK)
	assert.False(t, urlOK.Diagnostics.HasError())
	for _, invalid := range []string{"https://example.com", "redis:///missing-host", "redis:opaque"} {
		var response validator.StringResponse
		redisURLValidator{}.ValidateString(ctx, validator.StringRequest{ConfigValue: types.StringValue(invalid)}, &response)
		assert.True(t, response.Diagnostics.HasError(), invalid)
	}

	assert.Contains(t, customvalidators.LowercaseTags{}.Description(ctx), "lower case")
	assert.Equal(t, customvalidators.LowercaseTags{}.Description(ctx), customvalidators.LowercaseTags{}.MarkdownDescription(ctx))
	tags, diags := types.MapValueFrom(ctx, types.StringType, map[string]string{"Market": "EMEA"})
	require.False(t, diags.HasError())
	tagResponse := validator.MapResponse{}
	customvalidators.LowercaseTags{}.ValidateMap(ctx, validator.MapRequest{Path: path.Root("tags"), ConfigValue: tags}, &tagResponse)
	assert.True(t, tagResponse.Diagnostics.HasError())
	assert.Contains(t, tagResponse.Diagnostics.Errors()[0].Detail(), "tag keys and values must be lower case")
	customvalidators.LowercaseTags{}.ValidateMap(ctx, validator.MapRequest{ConfigValue: types.MapNull(types.StringType)}, &validator.MapResponse{})

	assert.Equal(t, "rediscloud.customtypes.DatabaseAlertSetType", customtypes.NewDatabaseAlertSetType().String())
	assert.Equal(t, "rediscloud.customtypes.DatabaseModuleSetType", customtypes.NewDatabaseModuleSetType().String())
	assert.Equal(t, "rediscloud.customtypes.RemoteBackupListType", customtypes.NewRemoteBackupListType().String())
	assert.True(t, customtypes.NewDatabaseAlertSetType().ValueType(ctx).Type(ctx).Equal(customtypes.NewDatabaseAlertSetType()))
	assert.True(t, customtypes.NewDatabaseModuleSetType().ValueType(ctx).Type(ctx).Equal(customtypes.NewDatabaseModuleSetType()))
	assert.True(t, customtypes.NewRemoteBackupListType().ValueType(ctx).Type(ctx).Equal(customtypes.NewRemoteBackupListType()))
	converted, convertDiags := customtypes.NewDatabaseAlertSetType().ValueFromSet(ctx, types.SetNull(customtypes.NewDatabaseAlertSetType().ElementType()))
	require.False(t, convertDiags.HasError())
	assert.True(t, converted.(customtypes.DatabaseAlertSetValue).IsNull())
	moduleConverted, moduleDiags := customtypes.NewDatabaseModuleSetType().ValueFromSet(ctx, types.SetNull(customtypes.NewDatabaseModuleSetType().ElementType()))
	require.False(t, moduleDiags.HasError())
	assert.True(t, moduleConverted.(customtypes.DatabaseModuleSetValue).IsNull())
	backupConverted, backupDiags := customtypes.NewRemoteBackupListType().ValueFromList(ctx, types.ListNull(customtypes.NewRemoteBackupListType().ElementType()))
	require.False(t, backupDiags.HasError())
	assert.True(t, backupConverted.(customtypes.RemoteBackupListValue).IsNull())
	unknownModules := customtypes.DatabaseModuleSetValue{SetValue: types.SetUnknown(customtypes.NewDatabaseModuleSetType().ElementType())}
	unknownTF, err := unknownModules.ToTerraformValue(ctx)
	require.NoError(t, err)
	assert.False(t, unknownTF.IsKnown())
	unknownBackups := customtypes.RemoteBackupListValue{ListValue: types.ListUnknown(customtypes.NewRemoteBackupListType().ElementType())}
	unknownBackupTF, err := unknownBackups.ToTerraformValue(ctx)
	require.NoError(t, err)
	assert.False(t, unknownBackupTF.IsKnown())

	alerts, diags := customtypes.NewDatabaseAlertSet(ctx, []customtypes.DatabaseAlertModel{{Name: types.StringValue("dataset-size"), Value: types.Int64Value(80)}})
	require.False(t, diags.HasError())
	modules, diags := customtypes.NewDatabaseModuleSet(ctx, []customtypes.DatabaseModuleModel{{Name: types.StringValue("RedisBloom")}})
	require.False(t, diags.HasError())
	hashes, diags := types.ListValueFrom(ctx, types.StringType, []string{"custom"})
	require.False(t, diags.HasError())
	replicas, diags := types.SetValueFrom(ctx, types.StringType, []string{"redis://host:6379"})
	require.False(t, diags.HasError())
	certificates, diags := types.ListValueFrom(ctx, types.StringType, []string{"cert"})
	require.False(t, diags.HasError())
	plan := testDatabasePlan()
	plan.Alert = alerts
	plan.Modules = modules
	plan.Password = types.StringValue("secret")
	plan.Port = types.Int64Value(10000)
	plan.RespVersion = types.StringValue("resp3")
	plan.QueryPerformanceFactor = types.StringValue("2x")
	plan.AverageItemSizeInBytes = types.Int64Value(100)
	plan.MemoryLimitInGB = types.Float64Value(2)
	plan.DatasetSizeInGB = types.Float64Null()
	created, createDiags := buildCreateDatabase(ctx, plan)
	require.False(t, createDiags.HasError())
	assert.Equal(t, "secret", redis.StringValue(created.Password))
	assert.Equal(t, 10000, redis.IntValue(created.PortNumber))
	assert.Equal(t, 2.0, redis.Float64Value(created.MemoryLimitInGB))
	require.Len(t, created.Modules, 1)

	plan.EnableTLS = types.BoolValue(true)
	plan.ClientTLSCertificates = certificates
	plan.ClientSSLCertificate = types.StringValue("ssl")
	plan.HashingPolicy = hashes
	plan.ReplicaOf = replicas
	plan.PeriodicBackupPath = types.StringValue("s3://bucket")
	plan.RamPercentage = types.Int64Value(25)
	updated, updateDiags := buildUpdateDatabase(ctx, plan, nil, redis.Bool(true))
	require.False(t, updateDiags.HasError())
	assert.True(t, redis.BoolValue(updated.EnableTls))
	assert.Equal(t, "ssl", redis.StringValue(updated.ClientSSLCertificate))
	assert.Equal(t, "s3://bucket", redis.StringValue(updated.PeriodicBackupPath))
	require.NotNil(t, updated.RegexRules)

	plan.EnableTLS = types.BoolValue(false)
	plan.ClientSSLCertificate = types.StringValue("")
	_, rejectedDiags := buildUpdateDatabase(ctx, plan, nil, redis.Bool(true))
	assert.True(t, rejectedDiags.HasError())
	assert.Contains(t, rejectedDiags.Errors()[0].Detail(), "TLS certificates may not be provided while enable_tls is false")
}

func databaseSchema(t *testing.T) schema.Schema {
	t.Helper()
	var response resource.SchemaResponse
	NewProDatabaseResource().Schema(context.Background(), resource.SchemaRequest{}, &response)
	require.False(t, response.Diagnostics.HasError())
	return response.Schema
}

func timedModel(model ProDatabaseModel) ProDatabaseModel {
	model.Timeouts = timeouts.Value{Object: types.ObjectNull(map[string]attr.Type{
		"create": types.StringType,
		"read":   types.StringType,
		"update": types.StringType,
		"delete": types.StringType,
	})}
	return model
}

func mustPlan(t *testing.T, resourceSchema schema.Schema, model ProDatabaseModel) tfsdk.Plan {
	t.Helper()
	model = timedModel(model)
	plan := tfsdk.Plan{Schema: resourceSchema}
	diags := plan.Set(context.Background(), &model)
	require.False(t, diags.HasError(), diags)
	return plan
}

func emptyState(resourceSchema schema.Schema) tfsdk.State {
	ctx := context.Background()
	terraformType := resourceSchema.Type().TerraformType(ctx).(tftypes.Object)
	values := map[string]tftypes.Value{}
	for name, attributeType := range terraformType.AttributeTypes {
		values[name] = tftypes.NewValue(attributeType, nil)
	}
	return tfsdk.State{Schema: resourceSchema, Raw: tftypes.NewValue(terraformType, values)}
}

func ReadyProDatabase(id int) *databases.Database {
	return &databases.Database{
		ID:                    redis.Int(id),
		Name:                  redis.String("example"),
		Protocol:              redis.String("redis"),
		RedisVersion:          redis.String("7.4"),
		RespVersion:           redis.String("resp3"),
		DataPersistence:       redis.String("none"),
		DataEvictionPolicy:    redis.String("volatile-lru"),
		Replication:           redis.Bool(true),
		ThroughputMeasurement: &databases.Throughput{By: redis.String("operations-per-second"), Value: redis.Int(1000)},
		DatasetSizeInGB:       redis.Float64(1),
		Security: &databases.Security{
			Password:          redis.String("generated"),
			SourceIPs:         []*string{redis.String("0.0.0.0/0")},
			EnableTls:         redis.Bool(false),
			EnableDefaultUser: redis.Bool(true),
		},
		Status: redis.String("active"),
	}
}
