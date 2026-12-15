package activeactive

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/RedisLabs/rediscloud-go-api/service/databases"
	redisTags "github.com/RedisLabs/rediscloud-go-api/service/tags"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/utils"
)

// createDatabase implements the Create operation for the active-active database resource.
func (r *activeActiveDatabaseResource) createDatabase(ctx context.Context, plan *ActiveActiveDatabaseModel, diagnostics *diag.Diagnostics, timeout time.Duration) {
	subId := int(plan.SubscriptionID.ValueInt64())

	// Acquire subscription mutex
	utils.SubscriptionMutex.Lock(subId)

	// Build alerts from plan
	alerts, diags := buildAlertsFromSet(ctx, plan.GlobalAlert)
	diagnostics.Append(diags...)
	if diagnostics.HasError() {
		utils.SubscriptionMutex.Unlock(subId)
		return
	}

	// Build modules from plan
	modules, diags := listToStringSlice(ctx, plan.GlobalModules)
	diagnostics.Append(diags...)
	if diagnostics.HasError() {
		utils.SubscriptionMutex.Unlock(subId)
		return
	}

	createModules := make([]*databases.Module, 0, len(modules))
	for _, module := range modules {
		createModules = append(createModules, &databases.Module{Name: redis.String(module)})
	}

	// Build source IPs from plan
	sourceIPs, diags := setToStringSlice(ctx, plan.GlobalSourceIPs)
	diagnostics.Append(diags...)
	if diagnostics.HasError() {
		utils.SubscriptionMutex.Unlock(subId)
		return
	}

	// Get regions from subscription to set up local throughputs
	regions, err := r.client.Client.Regions.List(ctx, subId)
	if err != nil {
		utils.SubscriptionMutex.Unlock(subId)
		diagnostics.AddError("Failed to get subscription regions", err.Error())
		return
	}

	overrides := map[string]OverrideRegionModel{}
	if !plan.OverrideRegion.IsNull() && !plan.OverrideRegion.IsUnknown() {
		var overrideRegions []OverrideRegionModel
		diags := plan.OverrideRegion.ElementsAs(ctx, &overrideRegions, false)
		diagnostics.Append(diags...)
		if diagnostics.HasError() {
			utils.SubscriptionMutex.Unlock(subId)
			return
		}
		for _, region := range overrideRegions {
			overrides[region.Name.ValueString()] = region
		}
	}

	localThroughputs := make([]*databases.LocalThroughput, 0, len(regions.Regions))
	for _, region := range regions.Regions {
		name := *region.Region
		readOps, writeOps := 1000, 1000
		if override, ok := overrides[name]; ok &&
			!override.LocalReadOperationsPerSecond.IsNull() && !override.LocalReadOperationsPerSecond.IsUnknown() &&
			!override.LocalWriteOperationsPerSecond.IsNull() && !override.LocalWriteOperationsPerSecond.IsUnknown() {
			readOps = int(override.LocalReadOperationsPerSecond.ValueInt64())
			writeOps = int(override.LocalWriteOperationsPerSecond.ValueInt64())
		}
		localThroughputs = append(localThroughputs, &databases.LocalThroughput{
			Region:                   redis.String(name),
			ReadOperationsPerSecond:  redis.Int(readOps),
			WriteOperationsPerSecond: redis.Int(writeOps),
		})
	}

	// Build create request
	createDatabase := databases.CreateActiveActiveDatabase{
		DryRun:                              redis.Bool(false),
		Name:                                redis.String(plan.Name.ValueString()),
		SupportOSSClusterAPI:                redis.Bool(plan.SupportOssClusterAPI.ValueBool()),
		AutoMinorVersionUpgrade:             redis.Bool(plan.AutoMinorVersionUpgrade.ValueBool()),
		UseExternalEndpointForOSSClusterAPI: redis.Bool(plan.ExternalEndpointForOssClusterAPI.ValueBool()),
		GlobalSourceIP:                      stringPtrSlice(sourceIPs),
		GlobalAlerts:                        alerts,
		GlobalModules:                       createModules,
		LocalThroughputMeasurement:          localThroughputs,
	}

	// Set optional fields
	if !plan.DataEviction.IsNull() && plan.DataEviction.ValueString() != "" {
		createDatabase.DataEvictionPolicy = redis.String(plan.DataEviction.ValueString())
	}

	if !plan.GlobalDataPersistence.IsNull() && plan.GlobalDataPersistence.ValueString() != "" {
		createDatabase.GlobalDataPersistence = redis.String(plan.GlobalDataPersistence.ValueString())
	}

	if !plan.GlobalPassword.IsNull() && plan.GlobalPassword.ValueString() != "" {
		createDatabase.GlobalPassword = redis.String(plan.GlobalPassword.ValueString())
	}
	// If passwordless is enabled, send empty password to the API. The ModifyPlan validation
	// prevents both from being set simultaneously; this ordering is a defensive measure.
	if plan.GlobalEnablePasswordless.ValueBool() {
		createDatabase.GlobalPassword = redis.String("")
	}

	if !plan.DatasetSizeInGB.IsNull() && plan.DatasetSizeInGB.ValueFloat64() > 0 {
		createDatabase.DatasetSizeInGB = redis.Float64(plan.DatasetSizeInGB.ValueFloat64())
	}

	if !plan.MemoryLimitInGB.IsNull() && plan.MemoryLimitInGB.ValueFloat64() > 0 {
		createDatabase.MemoryLimitInGB = redis.Float64(plan.MemoryLimitInGB.ValueFloat64())
	}

	if !plan.Port.IsNull() && plan.Port.ValueInt64() > 0 {
		createDatabase.PortNumber = redis.Int(int(plan.Port.ValueInt64()))
	}

	if !plan.GlobalRespVersion.IsNull() && plan.GlobalRespVersion.ValueString() != "" {
		createDatabase.RespVersion = redis.String(plan.GlobalRespVersion.ValueString())
	}

	if !plan.RedisVersion.IsNull() && plan.RedisVersion.ValueString() != "" {
		createDatabase.RedisVersion = redis.String(plan.RedisVersion.ValueString())
	}

	// Wait for subscription to be active before creating database
	if err := utils.WaitForSubscriptionToBeActive(ctx, subId, r.client, timeout); err != nil {
		utils.SubscriptionMutex.Unlock(subId)
		diagnostics.AddError("Subscription not active", err.Error())
		return
	}

	// Create the database
	dbId, err := r.client.Client.Database.ActiveActiveCreate(ctx, subId, createDatabase)
	if err != nil {
		utils.SubscriptionMutex.Unlock(subId)
		diagnostics.AddError("Failed to create database", err.Error())
		return
	}

	// Set the ID in plan
	plan.ID = types.StringValue(buildResourceId(subId, dbId))
	plan.DbID = types.Int64Value(int64(dbId))

	// Wait for database to be active
	if _, err := utils.WaitForDatabaseToBeActive(ctx, subId, dbId, r.client, timeout, false); err != nil {
		utils.SubscriptionMutex.Unlock(subId)
		diagnostics.AddError("Database failed to become active", err.Error())
		return
	}

	// Wait for subscription to be active
	if err := utils.WaitForSubscriptionToBeActive(ctx, subId, r.client, timeout); err != nil {
		utils.SubscriptionMutex.Unlock(subId)
		diagnostics.AddError("Subscription failed to become active", err.Error())
		return
	}

	// Release mutex before update (update will acquire it again)
	utils.SubscriptionMutex.Unlock(subId)

	// Some attributes on a database are not accessible by the create API.
	// Run the update function to apply any additional changes.
	r.updateDatabase(ctx, plan, nil, diagnostics, timeout)
	if diagnostics.HasError() {
		return
	}

	// Read back the state to get computed values
	r.readDatabase(ctx, plan, diagnostics, timeout)
}

// readDatabase implements the Read operation for the active-active database resource.
// Returns true if the resource was removed (not found).
func (r *activeActiveDatabaseResource) readDatabase(ctx context.Context, state *ActiveActiveDatabaseModel, diagnostics *diag.Diagnostics, timeout time.Duration) bool {
	subId, dbId, err := utils.ParseResourceId(state.ID.ValueString())
	if err != nil {
		diagnostics.AddError("Invalid resource ID", err.Error())
		return false
	}

	// Handle case where subscription_id is 0 (not importing)
	if subId == 0 {
		subId = int(state.SubscriptionID.ValueInt64())
	}

	// Get the database from API
	db, err := r.client.Client.Database.GetActiveActive(ctx, subId, dbId)
	if err != nil {
		notFound := &databases.NotFound{}
		if errors.As(err, &notFound) {
			log.Printf("[DEBUG] Database %d not found, removing from state", dbId)
			return true
		}
		diagnostics.AddError("Failed to read database", err.Error())
		return false
	}

	// Set basic fields
	state.SubscriptionID = types.Int64Value(int64(subId))
	state.DbID = types.Int64Value(int64(redis.IntValue(db.ID)))
	state.Name = types.StringValue(redis.StringValue(db.Name))
	state.DataEviction = types.StringValue(redis.StringValue(db.DataEvictionPolicy))
	state.SupportOssClusterAPI = types.BoolValue(redis.BoolValue(db.SupportOSSClusterAPI))
	state.ExternalEndpointForOssClusterAPI = types.BoolValue(redis.BoolValue(db.UseExternalEndpointForOSSClusterAPI))
	if state.RedisVersion.IsNull() || state.RedisVersion.ValueString() == "" {
		state.RedisVersion = types.StringPointerValue(db.RedisVersion)
	}
	state.RedisVersionActual = types.StringPointerValue(db.RedisVersion)

	// Set global_data_persistence - Optional+Computed, always from API
	utils.SetStringFromAPI(&state.GlobalDataPersistence, db.GlobalDataPersistence)

	// Set global_password - Optional+Computed, always from API
	utils.SetStringFromAPI(&state.GlobalPassword, db.GlobalPassword)

	// Derive global_enable_passwordless from API response
	// The API returns an empty password string for passwordless databases
	globalPasswordless := db.GlobalPassword != nil && redis.StringValue(db.GlobalPassword) == ""
	state.GlobalEnablePasswordless = types.BoolValue(globalPasswordless)

	// Set global_enable_default_user - Optional+Computed with default
	utils.SetBoolFromAPI(&state.GlobalEnableDefaultUser, db.GlobalEnableDefaultUser, true)

	utils.SetBoolFromAPI(&state.AutoMinorVersionUpgrade, db.AutoMinorVersionUpgrade, true)

	// Handle global_source_ips - preserve user's custom value or compute defaults
	currentSourceIPs, diags := setToStringSlice(ctx, state.GlobalSourceIPs)
	diagnostics.Append(diags...)
	if diagnostics.HasError() {
		return false
	}

	var globalSourceIPs []string
	if !isDefaultGlobalSourceIPs(currentSourceIPs) {
		// User has a custom value - preserve it
		globalSourceIPs = currentSourceIPs
	} else {
		// No custom value - compute default based on subscription's public_endpoint_access
		if err := utils.WaitForSubscriptionToBeActive(ctx, subId, r.client, timeout); err != nil {
			diagnostics.AddError("Failed to wait for subscription", err.Error())
			return false
		}
		subscription, err := r.client.Client.Subscription.Get(ctx, subId)
		if err != nil {
			diagnostics.AddError("Failed to get subscription", err.Error())
			return false
		}

		if subscription.PublicEndpointAccess != nil && !*subscription.PublicEndpointAccess {
			globalSourceIPs = defaultPrivateIPRanges
		} else {
			globalSourceIPs = []string{defaultPublicSourceIP}
		}
	}

	sourceIPSet, diags := stringSliceToSet(globalSourceIPs)
	diagnostics.Append(diags...)
	if diagnostics.HasError() {
		return false
	}
	state.GlobalSourceIPs = sourceIPSet

	// Set enable_tls from first region database (Optional+Computed with default false)
	if len(db.CrdbDatabases) > 0 && db.CrdbDatabases[0].Security != nil {
		state.EnableTLS = types.BoolValue(redis.BoolValue(db.CrdbDatabases[0].Security.EnableTls))
	}

	// Handle memory/dataset size - only set one based on what's in config
	// Must explicitly set unused field to Null (not Unknown) after apply
	if len(db.CrdbDatabases) > 0 {
		memorySetInConfig := utils.IsConfigured(state.MemoryLimitInGB) && state.MemoryLimitInGB.ValueFloat64() > 0
		datasetSetInConfig := utils.IsConfigured(state.DatasetSizeInGB) && state.DatasetSizeInGB.ValueFloat64() > 0

		if memorySetInConfig {
			if db.CrdbDatabases[0].MemoryLimitInGB != nil {
				state.MemoryLimitInGB = types.Float64Value(redis.Float64Value(db.CrdbDatabases[0].MemoryLimitInGB))
			}
			state.DatasetSizeInGB = types.Float64Null()
		} else if datasetSetInConfig || (!memorySetInConfig && !datasetSetInConfig) {
			if db.CrdbDatabases[0].DatasetSizeInGB != nil {
				state.DatasetSizeInGB = types.Float64Value(redis.Float64Value(db.CrdbDatabases[0].DatasetSizeInGB))
			}
			state.MemoryLimitInGB = types.Float64Null()
		}
	}

	// Build public and private endpoint maps
	publicEndpoints := make(map[string]string)
	privateEndpoints := make(map[string]string)
	for _, regionDb := range db.CrdbDatabases {
		region := redis.StringValue(regionDb.Region)
		publicEndpoints[region] = redis.StringValue(regionDb.PublicEndpoint)
		privateEndpoints[region] = redis.StringValue(regionDb.PrivateEndpoint)
	}

	publicEndpointMap, diags := stringMapToMap(publicEndpoints)
	diagnostics.Append(diags...)
	state.PublicEndpoint = publicEndpointMap

	privateEndpointMap, diags := stringMapToMap(privateEndpoints)
	diagnostics.Append(diags...)
	state.PrivateEndpoint = privateEndpointMap

	// Set modules - preserve null if user didn't configure and API returns empty
	apiModules := flattenModulesToNames(db.Modules)
	if !utils.IsConfigured(state.GlobalModules) && len(apiModules) == 0 {
		state.GlobalModules = types.ListNull(types.StringType)
	} else {
		modulesList, diags := stringSliceToList(apiModules)
		diagnostics.Append(diags...)
		state.GlobalModules = modulesList
	}

	// Build override_region from API response, but only for regions that are in state
	overrideRegionConfigs, diags := r.buildOverrideRegionFromAPI(ctx, db, state)
	diagnostics.Append(diags...)
	if diagnostics.HasError() {
		return false
	}
	state.OverrideRegion = overrideRegionConfigs

	// Read tags using the tags service
	tagResponse, err := r.client.Client.Tags.Get(ctx, subId, dbId)
	if err != nil {
		// Tags might not be available, log but don't fail
		log.Printf("[DEBUG] Failed to get tags for database %d: %v", dbId, err)
		if state.Tags.IsUnknown() {
			state.Tags = types.MapNull(types.StringType)
		}
	} else if tagResponse != nil && tagResponse.Tags != nil && len(*tagResponse.Tags) > 0 {
		tagMap := make(map[string]string)
		for _, tag := range *tagResponse.Tags {
			tagMap[redis.StringValue(tag.Key)] = redis.StringValue(tag.Value)
		}
		tagsValue, diags := stringMapToMap(tagMap)
		diagnostics.Append(diags...)
		state.Tags = tagsValue
	} else if !utils.IsConfigured(state.Tags) {
		state.Tags = types.MapNull(types.StringType)
	}

	ensureNoUnknownFields(state)

	return false
}

// ensureNoUnknownFields converts Unknown values to Null for Optional-only fields.
// These fields are not read from the API, so if the user didn't provide them in config
// they remain Unknown after Create. Plugin Framework requires all fields to be Known
// or Null after apply - Unknown values cause errors.
func ensureNoUnknownFields(state *ActiveActiveDatabaseModel) {
	if state.Port.IsUnknown() {
		state.Port = types.Int64Null()
	}
	if state.GlobalRespVersion.IsUnknown() {
		state.GlobalRespVersion = types.StringNull()
	}
	if state.ClientSSLCertificate.IsUnknown() {
		state.ClientSSLCertificate = types.StringNull()
	}
	if state.ClientTLSCertificates.IsUnknown() {
		state.ClientTLSCertificates = types.ListNull(types.StringType)
	}
	if state.GlobalAlert.IsUnknown() {
		state.GlobalAlert = types.SetNull(types.ObjectType{AttrTypes: getAlertAttrTypes()})
	}
}

// updateDatabase implements the Update operation for the active-active database resource.
func (r *activeActiveDatabaseResource) updateDatabase(ctx context.Context, plan *ActiveActiveDatabaseModel, state *ActiveActiveDatabaseModel, diagnostics *diag.Diagnostics, timeout time.Duration) {
	subId, dbId, err := utils.ParseResourceId(plan.ID.ValueString())
	if err != nil {
		diagnostics.AddError("Invalid resource ID", err.Error())
		return
	}

	// Acquire subscription mutex
	utils.SubscriptionMutex.Lock(subId)
	defer utils.SubscriptionMutex.Unlock(subId)

	// Update database version first if changed
	if !plan.RedisVersion.IsNull() && state != nil && !state.RedisVersion.IsNull() && plan.RedisVersion.ValueString() != state.RedisVersion.ValueString() && plan.RedisVersion.ValueString() != state.RedisVersionActual.ValueString() {
		upgradeVersionRequest := databases.UpgradeRedisVersion{TargetRedisVersion: plan.RedisVersion.ValueStringPointer()}
		if err := r.client.Client.Database.UpgradeRedisVersion(ctx, subId, dbId, upgradeVersionRequest); err != nil {
			diagnostics.AddError("Failed to upgrade database version", err.Error())
			return
		}

		// Wait for database to be active
		if _, err := utils.WaitForDatabaseToBeActive(ctx, subId, dbId, r.client, timeout, false); err != nil {
			diagnostics.AddError("Database failed to become active after update", err.Error())
			return
		}

		// Wait for subscription to be active
		if err := utils.WaitForSubscriptionToBeActive(ctx, subId, r.client, timeout); err != nil {
			diagnostics.AddError("Subscription failed to become active after update", err.Error())
			return
		}
	}

	// Build alerts from plan
	alerts, diags := buildAlertsFromSet(ctx, plan.GlobalAlert)
	diagnostics.Append(diags...)
	if diagnostics.HasError() {
		return
	}

	// Build source IPs from plan
	globalSourceIPs, diags := setToStringSlice(ctx, plan.GlobalSourceIPs)
	diagnostics.Append(diags...)
	if diagnostics.HasError() {
		return
	}

	// Build regions from override_region
	regions, diags := r.buildRegionsFromPlan(ctx, plan)
	diagnostics.Append(diags...)
	if diagnostics.HasError() {
		return
	}

	// Build update request
	update := databases.UpdateActiveActiveDatabase{
		GlobalAlerts:   &alerts,
		GlobalSourceIP: stringPtrSlice(globalSourceIPs),
		Regions:        regions,
	}

	if !plan.Name.IsNull() && state != nil && !state.Name.IsNull() && plan.Name.ValueString() != state.Name.ValueString() {
		update.Name = redis.String(plan.Name.ValueString())
	}

	// Set size fields (one must be set)
	if !plan.DatasetSizeInGB.IsNull() && plan.DatasetSizeInGB.ValueFloat64() > 0 {
		update.DatasetSizeInGB = redis.Float64(plan.DatasetSizeInGB.ValueFloat64())
	}

	if !plan.MemoryLimitInGB.IsNull() && plan.MemoryLimitInGB.ValueFloat64() > 0 {
		update.MemoryLimitInGB = redis.Float64(plan.MemoryLimitInGB.ValueFloat64())
	}

	// Handle global_source_ips defaults based on subscription's public_endpoint_access setting
	if isDefaultGlobalSourceIPs(globalSourceIPs) {
		subscription, err := r.client.Client.Subscription.Get(ctx, subId)
		if err != nil {
			diagnostics.AddError("Failed to get subscription", err.Error())
			return
		}

		if subscription.PublicEndpointAccess != nil && !*subscription.PublicEndpointAccess {
			update.GlobalSourceIP = stringPtrSlice(defaultPrivateIPRanges)
		} else {
			update.GlobalSourceIP = []*string{redis.String(defaultPublicSourceIP)}
		}
	}

	// Set global password — passwordless takes priority
	if plan.GlobalEnablePasswordless.ValueBool() {
		update.GlobalPassword = redis.String("")
	} else if !plan.GlobalPassword.IsNull() && plan.GlobalPassword.ValueString() != "" {
		update.GlobalPassword = redis.String(plan.GlobalPassword.ValueString())
	} else if state != nil && !state.GlobalEnablePasswordless.IsNull() && state.GlobalEnablePasswordless.ValueBool() && !plan.GlobalEnablePasswordless.ValueBool() {
		// Transitioning from passwordless to password-protected without providing a password
		diagnostics.AddError(
			"Password required",
			"When disabling passwordless mode, you must provide a 'global_password'",
		)
		return
	}

	// Set global data persistence
	if !plan.GlobalDataPersistence.IsNull() && plan.GlobalDataPersistence.ValueString() != "" {
		update.GlobalDataPersistence = redis.String(plan.GlobalDataPersistence.ValueString())
	}

	// BUG FIX: Use direct value access instead of deprecated GetOkExists
	// Since the field has Default: true, we can safely use the value directly
	update.GlobalEnableDefaultUser = redis.Bool(plan.GlobalEnableDefaultUser.ValueBool())
	update.AutoMinorVersionUpgrade = redis.Bool(plan.AutoMinorVersionUpgrade.ValueBool())

	// Set OSS cluster API fields
	update.SupportOSSClusterAPI = redis.Bool(plan.SupportOssClusterAPI.ValueBool())
	update.UseExternalEndpointForOSSClusterAPI = redis.Bool(plan.ExternalEndpointForOssClusterAPI.ValueBool())

	// Set data eviction
	if !plan.DataEviction.IsNull() && plan.DataEviction.ValueString() != "" {
		update.DataEvictionPolicy = redis.String(plan.DataEviction.ValueString())
	}

	// Handle TLS configuration
	enableTLS := plan.EnableTLS.ValueBool()
	clientSSLCertificate := plan.ClientSSLCertificate.ValueString()
	clientTLSCertificates, diags := listToStringSlice(ctx, plan.ClientTLSCertificates)
	diagnostics.Append(diags...)
	if diagnostics.HasError() {
		return
	}

	if enableTLS {
		update.EnableTls = redis.Bool(true)
		if clientSSLCertificate != "" {
			update.ClientSSLCertificate = redis.String(clientSSLCertificate)
			update.ClientTLSCertificates = &[]*string{}
		}
		if len(clientTLSCertificates) > 0 {
			tlsCerts := stringPtrSlice(clientTLSCertificates)
			update.ClientTLSCertificates = &tlsCerts
		}
	} else {
		if clientSSLCertificate != "" {
			// mTLS (backward compatibility): enable_tls=false, non-empty client_ssl_certificate
			update.ClientSSLCertificate = redis.String(clientSSLCertificate)
		} else if len(clientTLSCertificates) > 0 {
			diagnostics.AddError("Invalid TLS configuration", "TLS certificates may not be provided while enable_tls is false")
			return
		} else {
			update.EnableTls = redis.Bool(false)
		}
	}

	// Execute update
	if err := r.client.Client.Database.ActiveActiveUpdate(ctx, subId, dbId, update); err != nil {
		diagnostics.AddError("Failed to update database", err.Error())
		return
	}

	// Wait for database to be active
	if _, err := utils.WaitForDatabaseToBeActive(ctx, subId, dbId, r.client, timeout, false); err != nil {
		diagnostics.AddError("Database failed to become active after update", err.Error())
		return
	}

	// Wait for subscription to be active
	if err := utils.WaitForSubscriptionToBeActive(ctx, subId, r.client, timeout); err != nil {
		diagnostics.AddError("Subscription failed to become active after update", err.Error())
		return
	}

	// Update tags using the tags service
	// When tags is null (not in config), delete all tags by sending empty list
	tagList := make([]*redisTags.Tag, 0)
	if !plan.Tags.IsNull() {
		tags, diags := mapToStringMap(ctx, plan.Tags)
		diagnostics.Append(diags...)
		if diagnostics.HasError() {
			return
		}

		for k, v := range tags {
			tagList = append(tagList, &redisTags.Tag{
				Key:   redis.String(k),
				Value: redis.String(v),
			})
		}
	}

	if err := r.client.Client.Tags.Put(ctx, subId, dbId, redisTags.AllTags{Tags: &tagList}); err != nil {
		diagnostics.AddError("Failed to update tags", err.Error())
		return
	}
}

// deleteDatabase implements the Delete operation for the active-active database resource.
func (r *activeActiveDatabaseResource) deleteDatabase(ctx context.Context, state *ActiveActiveDatabaseModel, diagnostics *diag.Diagnostics, timeout time.Duration) {
	subId, dbId, err := utils.ParseResourceId(state.ID.ValueString())
	if err != nil {
		diagnostics.AddError("Invalid resource ID", err.Error())
		return
	}

	// Acquire subscription mutex
	utils.SubscriptionMutex.Lock(subId)
	defer utils.SubscriptionMutex.Unlock(subId)

	// Wait for database to be active before deletion
	if _, err := utils.WaitForDatabaseToBeActive(ctx, subId, dbId, r.client, timeout, false); err != nil {
		diagnostics.AddError("Database not active", err.Error())
		return
	}

	// BUG FIX: Actually return the error instead of swallowing it
	if err := r.client.Client.Database.Delete(ctx, subId, dbId); err != nil {
		diagnostics.AddError("Failed to delete database", err.Error())
		return
	}

	// Wait for deletion to complete
	if err := waitForDatabaseToBeDeleted(ctx, subId, dbId, r.client, timeout); err != nil {
		diagnostics.AddError("Database deletion failed", err.Error())
		return
	}
}

// buildRegionsFromPlan builds the regions list for the update request from the plan.
func (r *activeActiveDatabaseResource) buildRegionsFromPlan(ctx context.Context, plan *ActiveActiveDatabaseModel) ([]*databases.LocalRegionProperties, diag.Diagnostics) {
	var allDiags diag.Diagnostics

	if plan.OverrideRegion.IsNull() || plan.OverrideRegion.IsUnknown() {
		return nil, nil
	}

	var overrideRegions []OverrideRegionModel
	diags := plan.OverrideRegion.ElementsAs(ctx, &overrideRegions, false)
	allDiags.Append(diags...)
	if allDiags.HasError() {
		return nil, allDiags
	}

	// Get global values for fallback
	globalSourceIPs, diags := setToStringSlice(ctx, plan.GlobalSourceIPs)
	allDiags.Append(diags...)

	globalAlerts, diags := buildAlertsFromSet(ctx, plan.GlobalAlert)
	allDiags.Append(diags...)

	if allDiags.HasError() {
		return nil, allDiags
	}

	regions := make([]*databases.LocalRegionProperties, 0, len(overrideRegions))
	for _, region := range overrideRegions {
		regionProps := &databases.LocalRegionProperties{
			Region: redis.String(region.Name.ValueString()),
		}

		// Set enable_default_user: use region override if explicitly configured,
		// otherwise fall back to global value. This ensures the API is explicitly
		// told what value to use rather than relying on API-side inheritance which
		// does not cascade global changes to regions that don't match the old global.
		if !region.EnableDefaultUser.IsNull() {
			regionProps.EnableDefaultUser = redis.Bool(region.EnableDefaultUser.ValueBool())
		} else {
			regionProps.EnableDefaultUser = redis.Bool(plan.GlobalEnableDefaultUser.ValueBool())
		}

		// Build override alerts or use global alerts
		overrideAlerts, diags := buildAlertsFromSet(ctx, region.OverrideGlobalAlert)
		allDiags.Append(diags...)
		if len(overrideAlerts) > 0 {
			regionProps.Alerts = &overrideAlerts
		} else if len(globalAlerts) > 0 {
			regionProps.Alerts = &globalAlerts
		}

		// Build override source IPs or use global source IPs
		overrideSourceIPs, diags := setToStringSlice(ctx, region.OverrideGlobalSourceIPs)
		allDiags.Append(diags...)
		if len(overrideSourceIPs) > 0 {
			regionProps.SourceIP = stringPtrSlice(overrideSourceIPs)
		} else if len(globalSourceIPs) > 0 {
			regionProps.SourceIP = stringPtrSlice(globalSourceIPs)
		}

		// Set data persistence
		if !region.OverrideGlobalDataPersistence.IsNull() && region.OverrideGlobalDataPersistence.ValueString() != "" {
			regionProps.DataPersistence = redis.String(region.OverrideGlobalDataPersistence.ValueString())
		} else if !plan.GlobalDataPersistence.IsNull() && plan.GlobalDataPersistence.ValueString() != "" {
			regionProps.DataPersistence = redis.String(plan.GlobalDataPersistence.ValueString())
		}

		// Set password — priority: region override passwordless > region override password > global passwordless > global password.
		// This priority order must match the global-level handling in updateDatabase.
		if region.OverrideGlobalEnablePasswordless.ValueBool() {
			regionProps.Password = redis.String("")
		} else if !region.OverrideGlobalPassword.IsNull() && region.OverrideGlobalPassword.ValueString() != "" {
			regionProps.Password = redis.String(region.OverrideGlobalPassword.ValueString())
		} else if !region.OverrideGlobalEnablePasswordless.IsNull() && !region.OverrideGlobalEnablePasswordless.ValueBool() {
			allDiags.AddError(
				"Password required",
				"When disabling passwordless mode, you must provide a 'override_global_password'",
			)
		} else if plan.GlobalEnablePasswordless.ValueBool() {
			regionProps.Password = redis.String("")
		} else if !plan.GlobalPassword.IsNull() && plan.GlobalPassword.ValueString() != "" {
			regionProps.Password = redis.String(plan.GlobalPassword.ValueString())
		}

		// Build backup plan
		backupConfig, diags := buildBackupPlan(ctx, region.RemoteBackup)
		allDiags.Append(diags...)
		if backupConfig != nil {
			regionProps.RemoteBackup = backupConfig
		}

		// Send throughput only when both attributes are set. An unrelated update
		// must not overwrite throughput managed on the regions resource.
		if !region.LocalReadOperationsPerSecond.IsNull() && !region.LocalReadOperationsPerSecond.IsUnknown() &&
			!region.LocalWriteOperationsPerSecond.IsNull() && !region.LocalWriteOperationsPerSecond.IsUnknown() {
			regionProps.LocalThroughputMeasurement = &databases.LocalThroughput{
				Region:                   redis.String(region.Name.ValueString()),
				ReadOperationsPerSecond:  redis.Int(int(region.LocalReadOperationsPerSecond.ValueInt64())),
				WriteOperationsPerSecond: redis.Int(int(region.LocalWriteOperationsPerSecond.ValueInt64())),
			}
		}

		regions = append(regions, regionProps)
	}

	return regions, allDiags
}

// buildOverrideRegionFromAPI builds the override_region set from the API response.
func (r *activeActiveDatabaseResource) buildOverrideRegionFromAPI(ctx context.Context, db *databases.ActiveActiveDatabase, state *ActiveActiveDatabaseModel) (types.Set, diag.Diagnostics) {
	var allDiags diag.Diagnostics

	alertAttrTypes := getAlertAttrTypes()
	remoteBackupAttrTypes := getRemoteBackupAttrTypes()
	overrideRegionAttrTypes := map[string]attr.Type{
		"name":                                types.StringType,
		"override_global_alert":               types.SetType{ElemType: types.ObjectType{AttrTypes: alertAttrTypes}},
		"override_global_password":            types.StringType,
		"override_global_enable_passwordless": types.BoolType,
		"override_global_source_ips":          types.SetType{ElemType: types.StringType},
		"override_global_data_persistence":    types.StringType,
		"enable_default_user":                 types.BoolType,
		"local_read_operations_per_second":    types.Int64Type,
		"local_write_operations_per_second":   types.Int64Type,
		"remote_backup":                       types.ListType{ElemType: types.ObjectType{AttrTypes: remoteBackupAttrTypes}},
	}

	// If no override_region in state, return null set
	if state.OverrideRegion.IsNull() || len(state.OverrideRegion.Elements()) == 0 {
		return types.SetNull(types.ObjectType{AttrTypes: overrideRegionAttrTypes}), nil
	}

	// Get the regions from state to know which ones to include
	var stateRegions []OverrideRegionModel
	diags := state.OverrideRegion.ElementsAs(ctx, &stateRegions, false)
	allDiags.Append(diags...)
	if allDiags.HasError() {
		return types.SetNull(types.ObjectType{AttrTypes: overrideRegionAttrTypes}), allDiags
	}

	stateRegionNames := make(map[string]*OverrideRegionModel)
	for i, r := range stateRegions {
		stateRegionNames[r.Name.ValueString()] = &stateRegions[i]
	}

	// Build override region configs from API response
	regionConfigs := make([]attr.Value, 0)
	for _, regionDb := range db.CrdbDatabases {
		regionName := redis.StringValue(regionDb.Region)

		// Only include regions that are in the state
		stateRegion, exists := stateRegionNames[regionName]
		if !exists {
			continue
		}

		// Build the region config
		regionConfig := map[string]attr.Value{
			"name": types.StringValue(regionName),
		}

		// Handle override_global_source_ips
		// Only set if the state had source IPs configured
		if stateRegion != nil && !stateRegion.OverrideGlobalSourceIPs.IsNull() && len(stateRegion.OverrideGlobalSourceIPs.Elements()) > 0 && regionDb.Security != nil {
			sourceIPs := stringSliceValue(regionDb.Security.SourceIPs)
			// Filter out default source IPs
			if !isDefaultGlobalSourceIPs(sourceIPs) {
				sourceIPSet, diags := stringSliceToSet(sourceIPs)
				allDiags.Append(diags...)
				regionConfig["override_global_source_ips"] = sourceIPSet
			} else {
				regionConfig["override_global_source_ips"] = types.SetNull(types.StringType)
			}
		} else {
			regionConfig["override_global_source_ips"] = types.SetNull(types.StringType)
		}

		// Handle override_global_data_persistence
		if stateRegion != nil && !stateRegion.OverrideGlobalDataPersistence.IsNull() && stateRegion.OverrideGlobalDataPersistence.ValueString() != "" {
			if regionDb.DataPersistence != nil {
				regionConfig["override_global_data_persistence"] = types.StringValue(redis.StringValue(regionDb.DataPersistence))
			} else {
				regionConfig["override_global_data_persistence"] = types.StringNull()
			}
		} else {
			regionConfig["override_global_data_persistence"] = types.StringNull()
		}

		// Handle override_global_enable_passwordless
		// Only set if user explicitly configured it — prevents TypeSet hash changes for users not using this feature
		regionPasswordless := false
		if stateRegion != nil && !stateRegion.OverrideGlobalEnablePasswordless.IsNull() {
			regionPassword := ""
			if regionDb.Security != nil && regionDb.Security.Password != nil {
				regionPassword = redis.StringValue(regionDb.Security.Password)
			}
			regionPasswordless = regionPassword == ""
			regionConfig["override_global_enable_passwordless"] = types.BoolValue(regionPasswordless)
		} else {
			regionConfig["override_global_enable_passwordless"] = types.BoolNull()
		}

		// Handle override_global_password
		// Preserve the user's configured value to avoid TypeSet hash mismatch.
		// If region is passwordless, password should be null regardless of state.
		if regionPasswordless {
			regionConfig["override_global_password"] = types.StringNull()
		} else if stateRegion != nil && !stateRegion.OverrideGlobalPassword.IsNull() && stateRegion.OverrideGlobalPassword.ValueString() != "" {
			regionConfig["override_global_password"] = stateRegion.OverrideGlobalPassword
		} else {
			regionConfig["override_global_password"] = types.StringNull()
		}

		// Handle override_global_alert
		if stateRegion != nil && !stateRegion.OverrideGlobalAlert.IsNull() && len(stateRegion.OverrideGlobalAlert.Elements()) > 0 {
			alertSet, diags := flattenAlertsToSet(regionDb.Alerts)
			allDiags.Append(diags...)
			regionConfig["override_global_alert"] = alertSet
		} else {
			alertSet, diags := types.SetValue(types.ObjectType{AttrTypes: alertAttrTypes}, []attr.Value{})
			allDiags.Append(diags...)
			regionConfig["override_global_alert"] = alertSet
		}

		// Handle enable_default_user
		// Only set if explicitly configured in state OR API value differs from global
		globalEnableDefaultUser := state.GlobalEnableDefaultUser.ValueBool()
		regionEnableDefaultUser := true
		if regionDb.Security != nil && regionDb.Security.EnableDefaultUser != nil {
			regionEnableDefaultUser = redis.BoolValue(regionDb.Security.EnableDefaultUser)
		}

		wasExplicitlyConfigured := stateRegion != nil && !stateRegion.EnableDefaultUser.IsNull()
		differsFromGlobal := regionEnableDefaultUser != globalEnableDefaultUser

		if wasExplicitlyConfigured || differsFromGlobal {
			regionConfig["enable_default_user"] = types.BoolValue(regionEnableDefaultUser)
		} else {
			// Inheriting from global - don't include in state
			regionConfig["enable_default_user"] = types.BoolNull()
		}

		// Handle remote_backup
		// Get storage_type from state since API doesn't return it
		stateStorageType := ""
		if stateRegion != nil && !stateRegion.RemoteBackup.IsNull() && len(stateRegion.RemoteBackup.Elements()) > 0 {
			var stateBackups []RemoteBackupModel
			diags := stateRegion.RemoteBackup.ElementsAs(ctx, &stateBackups, false)
			allDiags.Append(diags...)
			if len(stateBackups) > 0 {
				stateStorageType = stateBackups[0].StorageType.ValueString()
			}
		}
		backupList, diags := flattenBackupPlan(regionDb.Backup, stateStorageType)
		allDiags.Append(diags...)
		regionConfig["remote_backup"] = backupList

		// Copy API throughput into state only when the user set both attributes.
		// Otherwise leave them null so an upgrade does not plan a diff.
		readOps := types.Int64Null()
		writeOps := types.Int64Null()
		if stateRegion != nil && !stateRegion.LocalReadOperationsPerSecond.IsNull() && !stateRegion.LocalWriteOperationsPerSecond.IsNull() {
			if regionDb.ReadOperationsPerSecond != nil {
				readOps = types.Int64Value(int64(*regionDb.ReadOperationsPerSecond))
			}
			if regionDb.WriteOperationsPerSecond != nil {
				writeOps = types.Int64Value(int64(*regionDb.WriteOperationsPerSecond))
			}
		}
		regionConfig["local_read_operations_per_second"] = readOps
		regionConfig["local_write_operations_per_second"] = writeOps

		regionObj, diags := types.ObjectValue(overrideRegionAttrTypes, regionConfig)
		allDiags.Append(diags...)
		if allDiags.HasError() {
			continue
		}
		regionConfigs = append(regionConfigs, regionObj)
	}

	if len(regionConfigs) == 0 {
		return types.SetNull(types.ObjectType{AttrTypes: overrideRegionAttrTypes}), allDiags
	}

	return types.SetValue(types.ObjectType{AttrTypes: overrideRegionAttrTypes}, regionConfigs)
}
