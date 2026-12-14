package pro

import (
	"context"
	"fmt"
	"strconv"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/RedisLabs/rediscloud-go-api/service/databases"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/customtypes"
)

func (d *proDatabaseDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	if d.client == nil {
		resp.Diagnostics.AddError(
			"Provider Not Configured",
			"The provider client is not configured. This is an internal error - please report this to the provider developers.",
		)
		return
	}

	var model ProDatabaseDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &model)...)
	if resp.Diagnostics.HasError() {
		return
	}

	subId, err := strconv.Atoi(model.SubscriptionID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid Subscription ID", err.Error())
		return
	}

	list := d.client.Client.Database.List(ctx, subId)
	var matches []*databases.Database
	for list.Next() {
		if db := list.Value(); model.passesFilters(db) {
			matches = append(matches, db)
		}
	}
	if err := list.Err(); err != nil {
		resp.Diagnostics.AddError("Unable to List Pro Databases", err.Error())
		return
	}

	if len(matches) == 0 {
		resp.Diagnostics.AddError(
			"No Pro Databases Found",
			"Your query returned no results. Please change your search criteria and try again.",
		)
		return
	}

	if len(matches) > 1 {
		resp.Diagnostics.AddError(
			"Multiple Pro Databases Found",
			"Your query returned more than one result. Please use more specific search criteria and try again.",
		)
		return
	}

	// Some attributes are only returned when retrieving a single database.
	dbId := redis.IntValue(matches[0].ID)
	db, err := d.client.Client.Database.Get(ctx, subId, dbId)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Read Pro Database", err.Error())
		return
	}

	model.ID = types.StringValue(fmt.Sprintf("%d/%d", subId, dbId))
	model.DbID = types.Int64Value(int64(dbId))
	model.Name = types.StringValue(redis.StringValue(db.Name))
	model.Protocol = types.StringValue(redis.StringValue(db.Protocol))
	model.Region = types.StringValue(redis.StringValue(db.Region))
	model.MemoryLimitInGB = types.Float64Value(redis.Float64Value(db.MemoryLimitInGB))
	model.DatasetSizeInGB = types.Float64Value(redis.Float64Value(db.DatasetSizeInGB))
	model.SupportOSSClusterAPI = types.BoolValue(redis.BoolValue(db.SupportOSSClusterAPI))
	model.RespVersion = types.StringValue(redis.StringValue(db.RespVersion))
	model.DataPersistence = types.StringValue(redis.StringValue(db.DataPersistence))
	model.DataEviction = types.StringValue(redis.StringValue(db.DataEvictionPolicy))
	model.Replication = types.BoolValue(redis.BoolValue(db.Replication))
	model.PublicEndpoint = types.StringValue(redis.StringValue(db.PublicEndpoint))
	model.PrivateEndpoint = types.StringValue(redis.StringValue(db.PrivateEndpoint))
	model.QueryPerformanceFactor = types.StringPointerValue(db.QueryPerformanceFactor)
	model.RedisVersion = types.StringPointerValue(db.RedisVersion)

	model.ThroughputMeasurementBy = types.StringNull()
	model.ThroughputMeasurementValue = types.Int64Null()
	if db.ThroughputMeasurement != nil {
		model.ThroughputMeasurementBy = types.StringValue(redis.StringValue(db.ThroughputMeasurement.By))
		model.ThroughputMeasurementValue = types.Int64Value(int64(redis.IntValue(db.ThroughputMeasurement.Value)))
	}

	// An explicitly empty (non-nil) password on a redis-protocol database means
	// passwordless mode. A nil password means "not applicable".
	passwordless := false
	model.Password = types.StringNull()
	model.EnableTLS = types.BoolValue(db.Security != nil && redis.BoolValue(db.Security.EnableTls))
	model.EnableDefaultUser = types.BoolNull()
	var sourceIPs []*string
	if db.Security != nil {
		model.Password = types.StringValue(redis.StringValue(db.Security.Password))
		passwordless = redis.StringValue(db.Protocol) == "redis" && db.Security.Password != nil && *db.Security.Password == ""
		model.EnableDefaultUser = types.BoolValue(redis.BoolValue(db.Security.EnableDefaultUser))

		sourceIPs = db.Security.SourceIPs
	}
	model.EnablePasswordless = types.BoolValue(passwordless)

	var replicaEndpoints []*string
	if db.ReplicaOf != nil {
		replicaEndpoints = db.ReplicaOf.Endpoints
	}
	model.SourceIPs = databaseStringSetFromAPI(sourceIPs)
	model.ReplicaOf = databaseStringSetFromAPI(replicaEndpoints)

	model.HashingPolicy = types.ListNull(types.StringType)
	if db.Clustering != nil {
		hashingPolicy, diags := types.ListValueFrom(ctx, types.StringType, FlattenRegexRules(db.Clustering.RegexRules))
		resp.Diagnostics.Append(diags...)
		model.HashingPolicy = hashingPolicy
	}

	alerts, diags := customtypes.DatabaseAlertsFromAPI(ctx, db.Alerts)
	resp.Diagnostics.Append(diags...)
	model.Alert = alerts

	modules, diags := customtypes.DatabaseModulesFromAPI(ctx, db.Modules)
	resp.Diagnostics.Append(diags...)
	model.Module = modules

	autoMinorVersionUpgrade := true
	if db.AutoMinorVersionUpgrade != nil {
		autoMinorVersionUpgrade = redis.BoolValue(db.AutoMinorVersionUpgrade)
	}
	model.AutoMinorVersionUpgrade = types.BoolValue(autoMinorVersionUpgrade)

	// Lookup errors are forgiven: a latest status is sometimes unavailable.
	latestBackupStatus, err := d.client.Client.LatestBackup.Get(ctx, subId, dbId)
	if err != nil {
		latestBackupStatus = nil
	}
	backupStatus, diags := LatestBackupStatusFromAPI(ctx, latestBackupStatus)
	resp.Diagnostics.Append(diags...)
	model.LatestBackupStatus = backupStatus

	latestImportStatus, err := d.client.Client.LatestImport.Get(ctx, subId, dbId)
	if err != nil {
		latestImportStatus = nil
	}
	importStatus, diags := LatestImportStatusFromAPI(ctx, latestImportStatus)
	resp.Diagnostics.Append(diags...)
	model.LatestImportStatus = importStatus

	tagResponse, err := d.client.Client.Tags.Get(ctx, subId, dbId)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Read Pro Database Tags", err.Error())
		return
	}
	dbTags, diags := DatabaseTagsFromAPI(ctx, tagResponse)
	resp.Diagnostics.Append(diags...)
	model.Tags = dbTags

	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &model)...)
}

// The Pro and Active-Active APIs share this list. SDKv2 GetOk also treated
// zero and empty selectors as omitted.
func (model *ProDatabaseDataSourceModel) passesFilters(db *databases.Database) bool {
	id := model.DbID.ValueInt64()
	name := model.Name.ValueString()
	protocol := model.Protocol.ValueString()
	region := model.Region.ValueString()

	return !redis.BoolValue(db.ActiveActiveRedis) &&
		(id == 0 || id == int64(redis.IntValue(db.ID))) &&
		(name == "" || name == redis.StringValue(db.Name)) &&
		(protocol == "" || protocol == redis.StringValue(db.Protocol)) &&
		(region == "" || region == redis.StringValue(db.Region))
}
