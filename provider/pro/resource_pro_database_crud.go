package pro

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/RedisLabs/rediscloud-go-api/service/databases"
	redisTags "github.com/RedisLabs/rediscloud-go-api/service/tags"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/utils"
)

func (r *proDatabaseResource) publicEndpointAccess(ctx context.Context, subID int, diagnostics *diag.Diagnostics) *bool {
	subscription, err := r.client.Client.Subscription.Get(ctx, subID)
	if err != nil {
		diagnostics.AddError("Failed to read subscription", err.Error())
		return nil
	}
	if subscription.PublicEndpointAccess == nil {
		diagnostics.AddError("Missing public endpoint policy", "Cannot determine the subscription's default source IPs.")
	}
	return subscription.PublicEndpointAccess
}

func hasPublicSourceIP(ips types.Set) bool {
	for _, ip := range ips.Elements() {
		if ip.Equal(types.StringValue("0.0.0.0/0")) {
			return true
		}
	}
	return false
}

func (r *proDatabaseResource) validateSourceIPs(ctx context.Context, subID int, ips types.Set, diagnostics *diag.Diagnostics) {
	if hasPublicSourceIP(ips) {
		policy := r.publicEndpointAccess(ctx, subID, diagnostics)
		if policy != nil && !*policy {
			diagnostics.AddError("Invalid source IPs", "Public access is disabled on this subscription. Omit source_ips or configure private CIDRs.")
		}
	}
}

func (r *proDatabaseResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan ProDatabaseModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	timeout, diags := plan.Timeouts.Create(ctx, proDatabaseCreateDefaultTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if r.client == nil {
		resp.Diagnostics.AddError("Unconfigured resource", "The pro database resource has no API client.")
		return
	}
	if plan.SubscriptionID.IsNull() || plan.SubscriptionID.IsUnknown() {
		resp.Diagnostics.AddError("Missing subscription_id", "subscription_id must be known before the database can be created.")
		return
	}
	subID := int(plan.SubscriptionID.ValueInt64())
	utils.SubscriptionMutex.Lock(subID)
	locked := true
	defer func() {
		if locked {
			utils.SubscriptionMutex.Unlock(subID)
		}
	}()

	create, diags := buildCreateDatabase(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	version, _ := knownString(plan.RedisVersion)
	count, countDiags := moduleCount(ctx, plan.Modules)
	resp.Diagnostics.Append(countDiags...)
	if ShouldWarnRedis8Modules(version, count > 0) {
		resp.Diagnostics.Append(redis8ModulesWarning(version))
	}

	if err := utils.WaitForSubscriptionToBeActive(ctx, subID, r.client, timeout); err != nil {
		resp.Diagnostics.AddError("Subscription not active", err.Error())
		return
	}
	r.validateSourceIPs(ctx, subID, plan.SourceIPs, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	dbID, err := r.client.Client.Database.Create(ctx, subID, create)
	if err != nil {
		resp.Diagnostics.AddError("Failed to create database", err.Error())
		return
	}
	plan.ID = types.StringValue(utils.BuildResourceId(subID, dbID))
	plan.DbID = types.Int64Value(int64(dbID))
	defer func() {
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		if resp.Diagnostics.HasError() {
			// Terraform cannot persist unknown values. Keep the acknowledged ID and
			// known configuration if a wait or a subsequent write failed.
			recovered, err := tftypes.Transform(resp.State.Raw, func(_ *tftypes.AttributePath, value tftypes.Value) (tftypes.Value, error) {
				if !value.IsKnown() {
					return tftypes.NewValue(value.Type(), nil), nil
				}
				return value, nil
			})
			if err != nil {
				resp.Diagnostics.AddError("Failed to preserve database recovery state", err.Error())
				return
			}
			resp.State.Raw = recovered
		}
	}()

	if err := utils.WaitForDatabaseToBeActive(ctx, subID, dbID, r.client, timeout); err != nil {
		resp.Diagnostics.AddError("Database failed to become active", r.statusDetail(ctx, subID, dbID, err))
		return
	}
	if err := utils.WaitForSubscriptionToBeActive(ctx, subID, r.client, timeout); err != nil {
		resp.Diagnostics.AddError("Subscription failed to become active", r.statusDetail(ctx, subID, dbID, err))
		return
	}

	utils.SubscriptionMutex.Unlock(subID)
	locked = false

	// Attributes the create API does not accept are applied by update.
	r.updateDatabase(ctx, &plan, nil, &resp.Diagnostics, timeout)
	if resp.Diagnostics.HasError() {
		return
	}
	r.readDatabase(ctx, &plan, &resp.Diagnostics, timeout)
}

func (r *proDatabaseResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state ProDatabaseModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	readTimeout, diags := state.Timeouts.Read(ctx, proDatabaseReadDefaultTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()

	r.readDatabase(ctx, &state, &resp.Diagnostics, readTimeout)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *proDatabaseResource) readDatabase(ctx context.Context, state *ProDatabaseModel, diagnostics *diag.Diagnostics, timeout time.Duration) {
	if r.client == nil {
		diagnostics.AddError("Unconfigured resource", "The pro database resource has no API client.")
		return
	}
	subID, dbID, err := utils.ParseResourceId(state.ID.ValueString())
	if err != nil {
		diagnostics.AddError("Invalid resource ID", err.Error())
		return
	}

	db, err := r.waitDatabaseVisibility(ctx, subID, dbID, timeout, true)
	if err != nil {
		diagnostics.AddError("Failed to read database", err.Error())
		return
	}

	var access *bool
	if db.Security == nil {
		diagnostics.AddError("Missing database security", "The database response did not include security settings.")
		return
	}
	for _, ip := range db.Security.SourceIPs {
		if ip == nil {
			diagnostics.AddError("Invalid source IPs", "The database response contained a null source IP.")
			return
		}
	}
	// An explicit empty list is an observation. Only an omitted field can need a default.
	if db.Security.SourceIPs == nil {
		previous, diags := stringSet(ctx, state.SourceIPs)
		diagnostics.Append(diags...)
		if diagnostics.HasError() {
			return
		}
		if !isDefaultSourceIPStrings(previous) {
			diagnostics.AddError("Missing source IPs", "The database response omitted the configured source IPs.")
			return
		}
		if err := utils.WaitForSubscriptionToBeActive(ctx, subID, r.client, timeout); err != nil {
			diagnostics.AddError("Subscription not active", err.Error())
			return
		}
		access = r.publicEndpointAccess(ctx, subID, diagnostics)
		if diagnostics.HasError() {
			return
		}
	}

	response, err := r.client.Client.Tags.Get(ctx, subID, dbID)
	if err != nil {
		diagnostics.AddError("Failed to read database tags", err.Error())
		return
	}

	tags := make(map[string]string)
	if response.Tags != nil {
		for _, tag := range *response.Tags {
			tags[redis.StringValue(tag.Key)] = redis.StringValue(tag.Value)
		}
	}
	updated, diags := applyProDatabaseRead(ctx, *state, db, access, tags)
	diagnostics.Append(diags...)
	if diagnostics.HasError() {
		return
	}
	*state = updated
}

func (r *proDatabaseResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan ProDatabaseModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var state ProDatabaseModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.ID = state.ID
	plan.DbID = state.DbID

	updateTimeout, diags := plan.Timeouts.Update(ctx, proDatabaseUpdateDefaultTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, updateTimeout)
	defer cancel()

	r.updateDatabase(ctx, &plan, &state, &resp.Diagnostics, updateTimeout)
	if !resp.Diagnostics.HasError() {
		r.readDatabase(ctx, &plan, &resp.Diagnostics, updateTimeout)
	}
	if resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *proDatabaseResource) updateDatabase(ctx context.Context, plan *ProDatabaseModel, prior *ProDatabaseModel, diagnostics *diag.Diagnostics, timeout time.Duration) {
	if r.client == nil {
		diagnostics.AddError("Unconfigured resource", "The pro database resource has no API client.")
		return
	}
	subID, dbID, err := utils.ParseResourceId(plan.ID.ValueString())
	if err != nil {
		diagnostics.AddError("Invalid resource ID", err.Error())
		return
	}

	utils.SubscriptionMutex.Lock(subID)
	defer utils.SubscriptionMutex.Unlock(subID)

	version, _ := knownString(plan.RedisVersion)
	count, countDiags := moduleCount(ctx, plan.Modules)
	diagnostics.Append(countDiags...)
	if ShouldWarnRedis8Modules(version, count > 0) {
		diagnostics.Append(redis8ModulesWarning(version))
	}

	if err := utils.WaitForSubscriptionToBeActive(ctx, subID, r.client, timeout); err != nil {
		diagnostics.AddError("Subscription not active", err.Error())
		return
	}
	if err := utils.WaitForDatabaseToBeActive(ctx, subID, dbID, r.client, timeout); err != nil {
		diagnostics.AddError("Database not active", r.statusDetail(ctx, subID, dbID, err))
		return
	}

	// Validate the entire request before an irreversible version upgrade.
	var access *bool
	if plan.SourceIPs.IsNull() || plan.SourceIPs.IsUnknown() {
		// An unrelated edit must not widen a previously observed restriction.
		if prior == nil || prior.SourceIPs.IsNull() || hasPublicSourceIP(prior.SourceIPs) {
			access = r.publicEndpointAccess(ctx, subID, diagnostics)
		}
	} else if prior != nil {
		r.validateSourceIPs(ctx, subID, plan.SourceIPs, diagnostics)
	}
	if diagnostics.HasError() {
		return
	}
	update, updateDiags := buildUpdateDatabase(ctx, *plan, prior, access)
	diagnostics.Append(updateDiags...)
	tags, tagDiags := stringMap(ctx, plan.Tags)
	diagnostics.Append(tagDiags...)
	if diagnostics.HasError() {
		return
	}

	if prior != nil && shouldUpgradeRedisVersion(prior.RedisVersion, plan.RedisVersion, prior.RedisVersionActual) {
		target := plan.RedisVersion.ValueString()
		log.Printf("[INFO] Requesting Redis version change to %s...", target)
		upgradeErr := r.client.Client.Database.UpgradeRedisVersion(ctx, subID, dbID, databases.UpgradeRedisVersion{TargetRedisVersion: redis.String(target)})
		if upgradeErr != nil {
			diagnostics.AddError("Failed to change Redis version", fmt.Sprintf("failed to change Redis version to %s: %v", target, upgradeErr))
			return
		}
		// The SDK has waited for the upgrade task. Preserve the accepted target
		// even if a later operation in this Update fails.
		prior.RedisVersion = plan.RedisVersion
		log.Printf("[INFO] Redis version change request to %s accepted by API", target)
		if err := utils.WaitForDatabaseToBeActive(ctx, subID, dbID, r.client, timeout); err != nil {
			diagnostics.AddError("Database failed to become active after Redis version change", r.statusDetail(ctx, subID, dbID, err))
			return
		}
		if err := utils.WaitForSubscriptionToBeActive(ctx, subID, r.client, timeout); err != nil {
			diagnostics.AddError("Subscription failed to become active after Redis version change", err.Error())
			return
		}
	}

	if err := r.client.Client.Database.Update(ctx, subID, dbID, update); err != nil {
		diagnostics.AddError("Failed to update database", err.Error())
		return
	}
	if err := utils.WaitForDatabaseToBeActive(ctx, subID, dbID, r.client, timeout); err != nil {
		diagnostics.AddError("Database failed to become active", r.statusDetail(ctx, subID, dbID, err))
		return
	}
	if err := utils.WaitForSubscriptionToBeActive(ctx, subID, r.client, timeout); err != nil {
		diagnostics.AddError("Subscription failed to become active", err.Error())
		return
	}

	payload := make([]*redisTags.Tag, 0, len(tags))
	for key, value := range tags {
		payload = append(payload, &redisTags.Tag{Key: redis.String(key), Value: redis.String(value)})
	}
	if err := r.client.Client.Tags.Put(ctx, subID, dbID, redisTags.AllTags{Tags: &payload}); err != nil {
		diagnostics.AddError("Failed to write database tags", err.Error())
	}
}

func (r *proDatabaseResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state ProDatabaseModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	timeout, diags := state.Timeouts.Delete(ctx, proDatabaseDeleteDefaultTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if r.client == nil {
		resp.Diagnostics.AddError("Unconfigured resource", "The pro database resource has no API client.")
		return
	}
	subID, dbID, err := utils.ParseResourceId(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid resource ID", err.Error())
		return
	}

	utils.SubscriptionMutex.Lock(subID)
	defer utils.SubscriptionMutex.Unlock(subID)

	if err := utils.WaitForSubscriptionToBeActive(ctx, subID, r.client, timeout); err != nil {
		resp.Diagnostics.AddError("Subscription not active", err.Error())
		return
	}
	for {
		err := utils.WaitForDatabaseToBeActive(ctx, subID, dbID, r.client, timeout)
		if err == nil {
			break
		}
		var notFound *databases.NotFound
		if !errors.As(err, &notFound) {
			resp.Diagnostics.AddError("Database not active", r.statusDetail(ctx, subID, dbID, err))
			return
		}
		// Before DELETE, replica lag is indistinguishable from a missing database.
		if _, err := r.waitDatabaseVisibility(ctx, subID, dbID, timeout, true); err != nil {
			resp.Diagnostics.AddError("Failed to confirm database before deletion", err.Error())
			return
		}
	}
	if err := r.client.Client.Database.Delete(ctx, subID, dbID); err != nil {
		resp.Diagnostics.AddError("Failed to delete database", err.Error())
		return
	}
	if _, err := r.waitDatabaseVisibility(ctx, subID, dbID, timeout, false); err != nil {
		resp.Diagnostics.AddError("Failed to verify database deletion", err.Error())
		return
	}
	if err := utils.WaitForSubscriptionToBeActive(ctx, subID, r.client, timeout); err != nil {
		resp.Diagnostics.AddError("Subscription failed to become active", err.Error())
	}
}

// GET reads can lag the completed task. A managed database must be visible
// during refresh, and only its own 404 confirms absence after deletion.
func (r *proDatabaseResource) waitDatabaseVisibility(ctx context.Context, subID, dbID int, timeout time.Duration, wantPresent bool) (*databases.Database, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	for {
		db, err := r.client.Client.Database.Get(ctx, subID, dbID)
		var notFound *databases.NotFound
		if err != nil && !errors.As(err, &notFound) {
			return nil, err
		}
		if (err == nil) == wantPresent {
			return db, nil
		}
		select {
		case <-ctx.Done():
			if wantPresent {
				return nil, fmt.Errorf("database %d/%d was not found during refresh: %w", subID, dbID, ctx.Err())
			}
			return nil, fmt.Errorf("database %d/%d is still visible after deletion: %w", subID, dbID, ctx.Err())
		case <-time.After(r.client.WaitPollInterval(10 * time.Second)):
		}
	}
}

func (r *proDatabaseResource) statusDetail(ctx context.Context, subscriptionID, databaseID int, err error) string {
	db, getErr := r.client.Client.Database.Get(ctx, subscriptionID, databaseID)
	if getErr != nil || db == nil {
		return err.Error()
	}
	return observedStatusDetail(db.Status, err)
}
