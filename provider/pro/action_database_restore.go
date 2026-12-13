package pro

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/RedisLabs/rediscloud-go-api/service/databases"
	"github.com/RedisLabs/rediscloud-go-api/service/latest_imports"
	"github.com/RedisLabs/rediscloud-go-api/service/subscriptions"
	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-framework/action/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/utils"
)

type databaseRestoreAction struct{ api *client.ApiClient }
type restoreConfig struct {
	DatabaseID    types.String `tfsdk:"database_id"`
	SourceURIsEnv types.String `tfsdk:"source_uris_env"`
	SourceType    types.String `tfsdk:"source_type"`
	SourceURIs    types.List   `tfsdk:"source_uris"`
}

var restoreEnvName = regexp.MustCompile(`^REDISCLOUD_RESTORE_URIS_[A-Z0-9_]+$`)

var restoreSchemes = map[string][]string{
	"http":                {"http", "https"},
	"ftp":                 {"ftp", "ftps"},
	"aws-s3":              {"s3"},
	"azure-blob-storage":  {"abs"},
	"google-blob-storage": {"gs"},
	"redis":               {"redis"},
}

func NewDatabaseRestoreAction() action.Action { return &databaseRestoreAction{} }

func (a *databaseRestoreAction) Metadata(_ context.Context, req action.MetadataRequest, resp *action.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_database_restore"
}

func (a *databaseRestoreAction) Schema(_ context.Context, _ action.SchemaRequest, resp *action.SchemaResponse) {
	resp.Schema = schema.Schema{Description: "Restore data to a Redis Cloud Pro database. Importing replaces the target database contents. On Terraform 1.16 or later, use an after_create trigger with database_id = caller.id. For an explicitly invoked action, supply the target database ID directly.", Attributes: map[string]schema.Attribute{
		"database_id":     schema.StringAttribute{Required: true, Description: "Target Pro database ID in subscription_id/database_id format."},
		"source_type":     schema.StringAttribute{Required: true, Description: "One of aws-s3, google-blob-storage, azure-blob-storage, http, ftp or redis."},
		"source_uris":     schema.ListAttribute{Optional: true, ElementType: types.StringType, Description: "One or more backup file URIs, or one redis://[:password@]host:port URI. Use source_uris_env for authenticated URIs."},
		"source_uris_env": schema.StringAttribute{Optional: true, Description: "Name of a REDISCLOUD_RESTORE_URIS_* environment variable holding a JSON array of URIs. Read at invocation so credentials stay outside Terraform plans. Specify exactly one of source_uris or source_uris_env."},
	}}
}

func (a *databaseRestoreAction) Configure(_ context.Context, req action.ConfigureRequest, resp *action.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	api, ok := req.ProviderData.(*client.ApiClient)
	if !ok {
		resp.Diagnostics.AddError("Unexpected database restore client", "The provider supplied an incompatible API client.")
		return
	}
	a.api = api
}

func (a *databaseRestoreAction) ValidateConfig(ctx context.Context, req action.ValidateConfigRequest, resp *action.ValidateConfigResponse) {
	var c restoreConfig
	resp.Diagnostics.Append(req.Config.Get(ctx, &c)...)
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(c.validate()...)
	}
}

func (c restoreConfig) validate() diag.Diagnostics {
	var d diag.Diagnostics
	if !c.DatabaseID.IsUnknown() && !c.DatabaseID.IsNull() {
		sub, db, err := ToDatabaseId(c.DatabaseID.ValueString())
		if err != nil || sub <= 0 || db <= 0 {
			d.AddAttributeError(path.Root("database_id"), "Invalid database ID", "Use two positive IDs in subscription_id/database_id format.")
		}
	}
	source := c.SourceType.ValueString()
	_, ok := restoreSchemes[source]
	if !c.SourceType.IsUnknown() && !c.SourceType.IsNull() && !ok {
		d.AddAttributeError(path.Root("source_type"), "Unsupported restore source", "Choose aws-s3, google-blob-storage, azure-blob-storage, http, ftp or redis.")
	}
	if !c.SourceURIs.IsUnknown() && !c.SourceURIsEnv.IsUnknown() && c.SourceURIs.IsNull() == c.SourceURIsEnv.IsNull() {
		d.AddError("Invalid restore source configuration", "Specify exactly one of source_uris or source_uris_env.")
	}
	if !c.SourceURIsEnv.IsNull() && !c.SourceURIsEnv.IsUnknown() && !restoreEnvName.MatchString(c.SourceURIsEnv.ValueString()) {
		d.AddAttributeError(path.Root("source_uris_env"), "Invalid environment variable name", "Use the prefix REDISCLOUD_RESTORE_URIS_ followed by upper-case letters, digits or underscores.")
	}
	if c.SourceURIs.IsUnknown() || c.SourceURIs.IsNull() {
		return d
	}
	return append(d, c.validateURIs(false)...)
}

func (c restoreConfig) validateURIs(fromEnv bool) diag.Diagnostics {
	source := c.SourceType.ValueString()
	schemes, knownSource := restoreSchemes[source]
	var d diag.Diagnostics
	entries := c.SourceURIs.Elements()
	if len(entries) == 0 || (source == "redis" && len(entries) != 1) {
		d.AddAttributeError(path.Root("source_uris"), "Invalid number of restore sources", "Provide at least one file URI, or exactly one Redis URI.")
	}
	seen := map[string]bool{}
	for i, entry := range entries {
		value := entry.(types.String)
		if value.IsUnknown() {
			continue
		}
		raw := value.ValueString()
		at := path.Root("source_uris").AtListIndex(i)
		if fromEnv {
			at = path.Root("source_uris_env")
		}
		if seen[raw] {
			d.AddAttributeError(at, "Duplicate restore source", "Specify each source once.")
			continue
		}
		seen[raw] = true
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" || u.Scheme == "" || (knownSource && !slices.Contains(schemes, strings.ToLower(u.Scheme))) {
			d.AddAttributeError(at, "Invalid restore URI", "Use an absolute URI with the scheme and host required by the source type.")
			continue
		}
		if !fromEnv && (u.User != nil || u.RawQuery != "") {
			d.AddAttributeError(at, "Use an environment variable for authenticated URIs", "Pass the URI list via source_uris_env to keep credentials out of Terraform plans.")
		}
		if source == "redis" {
			port, err := strconv.Atoi(u.Port())
			if err != nil || port < 1 || port > 65535 || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
				d.AddAttributeError(at, "Invalid Redis endpoint", "Supply a host and port in the form redis://[:password@]host:port.")
			}
			if u.User != nil {
				password, exists := u.User.Password()
				if !exists || password == "" || strings.Contains(password, ":") || u.User.Username() != "" {
					d.AddAttributeError(at, "Invalid Redis credentials", "Use redis://:password@host:port. The import API does not support ACL usernames or colons in the password.")
				}
			}
		} else if knownSource && (u.Path == "" || u.Path == "/") {
			d.AddAttributeError(at, "Missing backup path", "Specify a backup file in each source URI.")
		}
	}
	return d
}

func (a *databaseRestoreAction) Invoke(ctx context.Context, req action.InvokeRequest, resp *action.InvokeResponse) {
	var cfg restoreConfig
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(cfg.validate()...)
	if resp.Diagnostics.HasError() {
		return
	}
	var uris []string
	if !cfg.SourceURIsEnv.IsNull() {
		value := os.Getenv(cfg.SourceURIsEnv.ValueString())
		if err := json.Unmarshal([]byte(value), &uris); err != nil {
			resp.Diagnostics.AddError("Invalid restore source environment variable", "Set the selected variable to a JSON array of URI strings on the Terraform runner.")
			return
		}
		values, diags := types.ListValueFrom(ctx, types.StringType, uris)
		resp.Diagnostics.Append(diags...)
		cfg.SourceURIs = values
		resp.Diagnostics.Append(cfg.validateURIs(true)...)
	} else {
		resp.Diagnostics.Append(cfg.SourceURIs.ElementsAs(ctx, &uris, false)...)
	}
	if resp.Diagnostics.HasError() {
		return
	}
	sub, db, err := ToDatabaseId(cfg.DatabaseID.ValueString())
	if err != nil || sub <= 0 || db <= 0 || len(uris) == 0 || cfg.SourceType.IsUnknown() {
		resp.Diagnostics.AddError("Unresolved restore configuration", "The target and the backup source must be known when the action runs.")
		return
	}
	sources := make([]*string, 0, len(uris))
	for _, uri := range uris {
		sources = append(sources, redis.String(uri))
	}
	ctx, cancel := context.WithTimeout(ctx, time.Hour)
	defer cancel()
	utils.SubscriptionMutex.Lock(sub)
	defer utils.SubscriptionMutex.Unlock(sub)
	if err := a.restore(ctx, sub, db, databases.Import{SourceType: cfg.SourceType.ValueStringPointer(), ImportFromURI: sources}); err != nil {
		resp.Diagnostics.AddError("Database restore failed", fmt.Sprintf("Database %d/%d: %s", sub, db, err))
	}
}

func (a *databaseRestoreAction) importStatus(ctx context.Context, sub, db int) (latest_imports.Resource, error) {
	status, err := a.api.Client.LatestImport.Get(ctx, sub, db)
	if err != nil || status == nil || status.Response == nil || status.Response.Error != nil {
		return latest_imports.Resource{}, errors.New("could not read the latest import status from Redis Cloud")
	}
	if status.Response.Resource == nil {
		return latest_imports.Resource{}, nil
	}
	return *status.Response.Resource, nil
}

func (a *databaseRestoreAction) restore(ctx context.Context, sub, db int, request databases.Import) error {
	// The import endpoint also accepts Active-Active IDs and replaces the target contents.
	subscription, err := a.api.Client.Subscription.Get(ctx, sub)
	if err != nil {
		return errors.New("could not verify the target subscription before restore")
	}
	if redis.StringValue(subscription.DeploymentType) != subscriptions.SubscriptionDeploymentTypeSingleRegion {
		return errors.New("restore requires a single-region Pro subscription")
	}
	prior, err := a.importStatus(ctx, sub, db)
	if err != nil {
		return err
	}
	previous := redis.StringValue(prior.Status)
	if previous == "importing" {
		return errors.New("an import is already running")
	}
	if err := a.api.Client.Database.Import(ctx, sub, db, request); err != nil {
		// CAPI task descriptions may echo credentials from source URIs.
		return errors.New("the import request failed; check the database task in Redis Cloud before retrying")
	}
	// The POST task confirms dispatch. The database reports transfer completion separately.
	started := previous == ""
	var startedAt *time.Time
	ticker := time.NewTicker(a.api.WaitPollInterval(5 * time.Second))
	defer ticker.Stop()
	for {
		latest, err := a.importStatus(ctx, sub, db)
		if err != nil {
			return err
		}
		status := redis.StringValue(latest.Status)
		if status == "importing" {
			started = true
			if latest.LastImportTime != nil && (startedAt == nil || latest.LastImportTime.After(*startedAt)) {
				startedAt = latest.LastImportTime
			}
		}
		// A replica can return the previous result even after reporting "importing".
		current := started || status != previous || latest.LastImportTime != nil
		if prior.LastImportTime != nil {
			current = latest.LastImportTime != nil && latest.LastImportTime.After(*prior.LastImportTime)
		}
		if startedAt != nil && (latest.LastImportTime == nil || latest.LastImportTime.Before(*startedAt)) {
			current = false
		}
		if current {
			switch status {
			case "succeeded":
				return nil
			case "failed":
				return errors.New("data import failed; inspect the latest import status for this database")
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("waiting for import completion: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}
