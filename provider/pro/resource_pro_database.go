package pro

import (
	"context"
	"fmt"
	"time"

	"github.com/RedisLabs/rediscloud-go-api/service/databases"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/float64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/float64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/customplanmodifiers"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/customtypes"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/customvalidators"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/utils"
)

var (
	_ resource.Resource                = &proDatabaseResource{}
	_ resource.ResourceWithConfigure   = &proDatabaseResource{}
	_ resource.ResourceWithImportState = &proDatabaseResource{}
	_ resource.ResourceWithModifyPlan  = &proDatabaseResource{}
)

const (
	proDatabaseCreateDefaultTimeout = 30 * time.Minute
	proDatabaseReadDefaultTimeout   = 10 * time.Minute
	proDatabaseUpdateDefaultTimeout = 30 * time.Minute
	proDatabaseDeleteDefaultTimeout = 10 * time.Minute
)

// proDatabaseResource is the framework implementation of rediscloud_subscription_database.
type proDatabaseResource struct {
	client *client.ApiClient
}

// NewProDatabaseResource returns the framework pro database resource.
func NewProDatabaseResource() resource.Resource {
	return &proDatabaseResource{}
}

func (r *proDatabaseResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_subscription_database"
}

func (r *proDatabaseResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	apiClient, ok := req.ProviderData.(*client.ApiClient)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *client.ApiClient, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}
	r.client = apiClient
}

func (r *proDatabaseResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Creates database resource within a pro subscription in your Redis Enterprise Cloud Account.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The ID of the resource in the format `subscription_id/db_id`",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"subscription_id": schema.Int64Attribute{
				Description: "Identifier of the pro subscription",
				Required:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.RequiresReplace(),
				},
			},
			"db_id": schema.Int64Attribute{
				Description: "Identifier of the database created",
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "A meaningful name to identify the database",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.LengthBetween(0, 40),
				},
			},
			"protocol": schema.StringAttribute{
				Description: "The protocol that will be used to access the database (either ‘redis’ or 'memcached’)",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("redis"),
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.OneOf(databases.ProtocolValues()...),
				},
			},
			"memory_limit_in_gb": schema.Float64Attribute{
				Description:        "Maximum memory usage for this specific database",
				DeprecationMessage: "Use `dataset_size_in_gb` instead. Databases configured with `memory_limit_in_gb` cannot be imported. This attribute will be removed in the next major version of the provider.",
				Optional:           true,
				Computed:           true,
				Validators: []validator.Float64{
					float64validator.ExactlyOneOf(path.MatchRoot("dataset_size_in_gb")),
				},
				PlanModifiers: []planmodifier.Float64{
					float64planmodifier.UseStateForUnknown(),
				},
			},
			"dataset_size_in_gb": schema.Float64Attribute{
				Description: "Maximum amount of data in the dataset for this specific database in GB",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Float64{
					float64planmodifier.UseStateForUnknown(),
				},
			},
			"redis_version": schema.StringAttribute{
				Description: "Defines the requested Redis database version. If omitted, the Redis version will be set to the default version. Use `redis_version_actual` to get the version on which the database is running.",
				Optional:    true,
				//TODO(TF3.0) drop Computed and stop writing redis_version from Read — makes the field write-only-by-convention (no plugin-framework migration), so state only ever holds what the user wrote in config and auto-upgrades can't drift state. DSF stays to heal state poisoned by older provider versions.
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"redis_version_actual": schema.StringAttribute{
				Description: "The actual Redis database version",
				Computed:    true,
			},
			"support_oss_cluster_api": schema.BoolAttribute{
				Description: "Support Redis open-source (OSS) Cluster API",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"resp_version": schema.StringAttribute{
				Description: "The database's RESP version",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"external_endpoint_for_oss_cluster_api": schema.BoolAttribute{
				Description: "Should use the external endpoint for open-source (OSS) Cluster API",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"data_persistence": schema.StringAttribute{
				Description: "Rate of database data persistence (in persistent storage)",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("none"),
			},
			"data_eviction": schema.StringAttribute{
				Description: "(Optional) The data items eviction policy (either: 'allkeys-lru', 'allkeys-lfu', 'allkeys-random', 'volatile-lru', 'volatile-lfu', 'volatile-random', 'volatile-ttl' or 'noeviction'. Default: 'volatile-lru')",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("volatile-lru"),
			},
			"replication": schema.BoolAttribute{
				Description: "Databases replication",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
			},
			"throughput_measurement_by": schema.StringAttribute{
				Description: "Throughput measurement method, (either ‘number-of-shards’ or ‘operations-per-second’)",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.OneOf("number-of-shards", "operations-per-second"),
				},
			},
			"throughput_measurement_value": schema.Int64Attribute{
				Description: "Throughput value (as applies to selected measurement method)",
				Required:    true,
			},
			"average_item_size_in_bytes": schema.Int64Attribute{
				Description:        "Relevant only to ram-and-flash clusters. Estimated average size (measured in bytes) of the items stored in the database",
				Optional:           true,
				Computed:           true,
				Default:            int64default.StaticInt64(0),
				DeprecationMessage: "Configure `ram_percentage` instead. This attribute will be removed in the next major version of the provider.",
				Validators: []validator.Int64{
					int64validator.ConflictsWith(path.MatchRoot("ram_percentage")),
				},
			},
			"ram_percentage": schema.Int64Attribute{
				Description: "Relevant only to ram-and-flash subscriptions. The percentage of data to be stored in RAM",
				Optional:    true,
				Computed:    true,
				Validators: []validator.Int64{
					int64validator.Between(0, 100),
				},
			},
			"password": schema.StringAttribute{
				Description: "Password used to access the database. If omitted (and enable_passwordless is false), a random password will be generated automatically. Cannot be used together with enable_passwordless",
				Optional:    true,
				Sensitive:   true,
				Computed:    true,
			},
			"enable_passwordless": schema.BoolAttribute{
				Description: "When 'true', the database is configured without a password. Only valid when the subscription has public_endpoint_access disabled. Cannot be used together with password. Default: 'false'",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"public_endpoint": schema.StringAttribute{
				Description: "Public endpoint to access the database",
				Computed:    true,
			},
			"private_endpoint": schema.StringAttribute{
				Description: "Private endpoint to access the database",
				Computed:    true,
			},
			"client_ssl_certificate": schema.StringAttribute{
				Description: "SSL certificate to authenticate user connections",
				Optional:    true,
				//TODO(TF3.0) make client_ssl_certificate nullable
				Computed: true,
				Default:  stringdefault.StaticString(""),
				Validators: []validator.String{
					stringvalidator.ConflictsWith(path.MatchRoot("client_tls_certificates")),
				},
			},
			"client_tls_certificates": schema.ListAttribute{
				Description: "TLS certificates to authenticate user connections",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
			},
			"periodic_backup_path": schema.StringAttribute{
				Description:        "Path that will be used to store database backup files",
				Optional:           true,
				DeprecationMessage: "Use the `remote_backup` block instead. This attribute will be removed in the next major version of the provider.",
				Validators: []validator.String{
					stringvalidator.ConflictsWith(path.MatchRoot("remote_backup").AtListIndex(0)),
				},
				//TODO(TF3.0) make periodic_backup_path nullable
				Computed: true,
				Default:  stringdefault.StaticString(""),
			},
			"replica_of": schema.SetAttribute{
				Description: "Set of Redis database URIs, in the format `redis://user:password@host:port`, that this database will be a replica of. If the URI provided is Redis Labs Cloud instance, only host and port should be provided",
				Optional:    true,
				ElementType: types.StringType,
				Validators: []validator.Set{
					setvalidator.ValueStringsAre(redisURLValidator{}),
				},
			},
			"query_performance_factor": schema.StringAttribute{
				Description: "Query performance factor for this specific database",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					customplanmodifiers.UseStateIfEqualFold{},
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"source_ips": schema.SetAttribute{
				Description: "Set of CIDR addresses to allow access to the database",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
					setvalidator.ValueStringsAre(customvalidators.CIDR{}),
				},
			},
			"hashing_policy": schema.ListAttribute{
				Description: "Ordered list of regular expression rules to shard the database by. Omit, set to null, or use an empty list to preserve an existing policy. To restore Standard regex hashing, configure the built-in pair explicitly. Changing the policy can delete all existing database data, even during an in-place Terraform update. See https://redis.io/docs/latest/operate/rc/databases/configuration/clustering/",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
			},
			"enable_tls": schema.BoolAttribute{
				Description: "Use TLS for authentication",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"enable_default_user": schema.BoolAttribute{
				Description: "When 'true', enables connecting to the database with the 'default' user. Default: 'true'",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
			},
			"auto_minor_version_upgrade": schema.BoolAttribute{
				Description: "Automatically upgrades the database to newer minor versions within the same major release. Applies to version 8.4 and above. Default: 'true'",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
			},
			"port": schema.Int64Attribute{
				Description: "TCP port on which the database is available",
				Optional:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.RequiresReplace(),
				},
				Validators: []validator.Int64{
					int64validator.Between(10000, 19999),
				},
			},
			"tags": schema.MapAttribute{
				Description: "Tags for database management",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Validators: []validator.Map{
					customvalidators.LowercaseTags{},
				},
			},
			// SDKv2 stored modules as a set attribute (ConfigModeAttr), not a
			// block. A nested block would change configuration syntax and the
			// existing state type.
			"modules": schema.SetAttribute{
				Description: "Modules to be provisioned in the database. Note: NOT supported for Redis 8.0 and higher as modules are bundled by default.",
				Optional:    true,
				Computed:    true,
				ElementType: customtypes.NewDatabaseModuleSetType().ElementType(),
				CustomType:  customtypes.NewDatabaseModuleSetType(),
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
				},
			},
		},
		Blocks: map[string]schema.Block{
			"timeouts": timeouts.Block(ctx, timeouts.Opts{
				Create: true,
				Read:   true,
				Update: true,
				Delete: true,
			}),
			"alert": schema.SetNestedBlock{
				Description: "Set of alerts to enable on the database",
				CustomType:  customtypes.NewDatabaseAlertSetType(),
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							Description: "Alert name",
							Required:    true,
							Validators: []validator.String{
								stringvalidator.OneOf(databases.AlertNameValues()...),
							},
						},
						"value": schema.Int64Attribute{
							Description: "Alert value",
							Required:    true,
						},
					},
				},
			},
			"remote_backup": schema.ListNestedBlock{
				Description: "An object that specifies the backup options for the database",
				CustomType:  customtypes.NewRemoteBackupListType(),
				Validators: []validator.List{
					listvalidator.SizeAtMost(1),
				},
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"interval": schema.StringAttribute{
							Description: "Defines the frequency of the automatic backup",
							Required:    true,
							Validators: []validator.String{
								stringvalidator.OneOf(databases.BackupIntervals()...),
							},
						},
						"time_utc": schema.StringAttribute{
							Description: "Defines the hour automatic backups are made - only applicable when interval is `every-12-hours` or `every-24-hours`",
							Optional:    true,
							Computed:    true,
							PlanModifiers: []planmodifier.String{
								backupTimePlanModifier{},
							},
							Validators: []validator.String{
								customvalidators.Time{},
							},
						},
						"storage_type": schema.StringAttribute{
							Description: "Defines the provider of the storage location",
							Required:    true,
							Validators: []validator.String{
								stringvalidator.OneOf(databases.BackupStorageTypes()...),
							},
						},
						"storage_path": schema.StringAttribute{
							Description: "Defines a URI representing the backup storage location",
							Required:    true,
						},
					},
				},
			},
		},
	}
}

func (r *proDatabaseResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var plan ProDatabaseModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var config ProDatabaseModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	hasState := !req.State.Raw.IsNull()
	var state ProDatabaseModel
	if hasState {
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	if hasState && !config.HashingPolicy.IsUnknown() && !config.HashingPolicy.IsNull() && len(config.HashingPolicy.Elements()) == 0 && len(state.HashingPolicy.Elements()) > 0 {
		priorRules, diags := stringList(ctx, state.HashingPolicy)
		resp.Diagnostics.Append(diags...)
		if !isDefaultRegexRules(priorRules) {
			// An explicit empty list keeps an existing custom policy.
			plan.HashingPolicy = state.HashingPolicy
		}
	}
	// SDKv2 can persist omitted collections as empty after refresh.
	if config.Tags.IsNull() {
		plan.Tags = config.Tags
		if hasState && !state.Tags.IsUnknown() && len(state.Tags.Elements()) == 0 {
			plan.Tags = state.Tags
		}
	}
	if config.ClientTLSCertificates.IsNull() {
		plan.ClientTLSCertificates = config.ClientTLSCertificates
		if hasState && !state.ClientTLSCertificates.IsUnknown() && len(state.ClientTLSCertificates.Elements()) == 0 {
			plan.ClientTLSCertificates = state.ClientTLSCertificates
		}
	}

	// Use the planned value. Config omits the schema default, so a null
	// enable_passwordless is false there and true on the plan when state or
	// the default says passwordless. The conflict check and the password
	// clear have to see the same value.
	if password, ok := knownString(config.Password); ok && plan.EnablePasswordless.ValueBool() {
		if err := ShouldRejectPasswordlessWithPassword(true, true, password); err != nil {
			resp.Diagnostics.AddError("Conflicting attributes", err.Error())
		}
	}
	if plan.EnablePasswordless.ValueBool() {
		plan.Password = types.StringValue("")
	} else if hasState && config.Password.IsNull() {
		plan.Password = state.Password
	}

	if !config.RemoteBackup.IsNull() && !config.RemoteBackup.IsUnknown() {
		backups, diags := config.RemoteBackup.AsModels(ctx)
		resp.Diagnostics.Append(diags...)
		if !diags.HasError() {
			for _, backup := range backups {
				timeUTC, ok := knownString(backup.TimeUTC)
				if ok && timeUTC != "" && !backup.Interval.IsUnknown() && backup.Interval.ValueString() != databases.BackupIntervalEvery12Hours && backup.Interval.ValueString() != databases.BackupIntervalEvery24Hours {
					resp.Diagnostics.AddError("Invalid remote_backup", remoteBackupIntervalError())
				}
			}
		}
	}

	if hasState && !plan.RemoteBackup.IsNull() && !plan.RemoteBackup.IsUnknown() && !state.RemoteBackup.IsNull() && !state.RemoteBackup.IsUnknown() {
		plannedBackups, plannedDiags := plan.RemoteBackup.AsModels(ctx)
		stateBackups, stateDiags := state.RemoteBackup.AsModels(ctx)
		resp.Diagnostics.Append(plannedDiags...)
		resp.Diagnostics.Append(stateDiags...)
		if !plannedDiags.HasError() && !stateDiags.HasError() && len(plannedBackups) == 1 && len(stateBackups) == 1 {
			plannedTime, plannedOK := knownString(plannedBackups[0].TimeUTC)
			stateTime, stateOK := knownString(stateBackups[0].TimeUTC)
			interval := plannedBackups[0].Interval.ValueString()
			if plannedOK && stateOK && customtypes.BackupTimesEquivalent(interval, stateTime, plannedTime) {
				plannedBackups[0].TimeUTC = stateBackups[0].TimeUTC
				updated, diags := customtypes.NewRemoteBackupList(ctx, plannedBackups)
				resp.Diagnostics.Append(diags...)
				if !diags.HasError() {
					plan.RemoteBackup = updated
				}
			}
		}
	}

	plan.RedisVersion = adjustRedisVersionPlan(config, plan, state, hasState)

	upgrading := hasState && shouldUpgradeRedisVersion(state.RedisVersion, plan.RedisVersion, state.RedisVersionActual)
	if upgrading && config.QueryPerformanceFactor.IsNull() {
		// Redis can set a new default for the query performance factor during an upgrade.
		plan.QueryPerformanceFactor = types.StringUnknown()
	}

	version := plan.RedisVersion.ValueString()
	// An out-of-band upgrade changes module handling even if the requested version stays older.
	if actual := state.RedisVersionActual.ValueString(); !upgrading && actual != "" {
		version = actual
	}
	if hasState && ShouldWarnRedis8Modules(version, len(config.Modules.Elements()) > 0) {
		logRedis8ModulesWarning(version)
	}
	if ShouldSuppressModuleDiffsForRedis8(version) {
		// A known empty set lets Terraform retain prior state when bundled modules are configured later.
		if hasState && !state.Modules.IsNull() {
			plan.Modules = state.Modules
		} else if config.Modules.IsNull() {
			empty, diags := customtypes.NewDatabaseModuleSet(ctx, []customtypes.DatabaseModuleModel{})
			resp.Diagnostics.Append(diags...)
			plan.Modules = empty
		}
	} else if (hasState || version != "") && config.Modules.IsNull() {
		plan.Modules = config.Modules
	}
	if hasState && !ShouldSuppressModuleDiffsForRedis8(version) &&
		!plan.Modules.IsUnknown() && !state.Modules.IsUnknown() && !plan.Modules.Equal(state.Modules) &&
		(!plan.Modules.IsNull() || len(state.Modules.Elements()) > 0) {
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root("modules"))
	}

	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
	if resp.Diagnostics.HasError() || !hasState {
		return
	}

	// Suppressed differences can leave only computed values unknown. Reuse
	// refreshed values only for a no-op, as an update can change them.
	unchanged := resp.Plan
	if plan.HashingPolicy.IsUnknown() && config.HashingPolicy.IsNull() {
		resp.Diagnostics.Append(unchanged.SetAttribute(ctx, path.Root("hashing_policy"), state.HashingPolicy)...)
	}
	if plan.RamPercentage.IsUnknown() && config.RamPercentage.IsNull() {
		resp.Diagnostics.Append(unchanged.SetAttribute(ctx, path.Root("ram_percentage"), state.RamPercentage)...)
	}
	if plan.SourceIPs.IsUnknown() && config.SourceIPs.IsNull() {
		resp.Diagnostics.Append(unchanged.SetAttribute(ctx, path.Root("source_ips"), state.SourceIPs)...)
	}
	if plan.RedisVersionActual.IsUnknown() {
		resp.Diagnostics.Append(unchanged.SetAttribute(ctx, path.Root("redis_version_actual"), state.RedisVersionActual)...)
	}
	if plan.PublicEndpoint.IsUnknown() {
		resp.Diagnostics.Append(unchanged.SetAttribute(ctx, path.Root("public_endpoint"), state.PublicEndpoint)...)
	}
	if plan.PrivateEndpoint.IsUnknown() {
		resp.Diagnostics.Append(unchanged.SetAttribute(ctx, path.Root("private_endpoint"), state.PrivateEndpoint)...)
	}
	if !resp.Diagnostics.HasError() && unchanged.Raw.Equal(req.State.Raw) {
		resp.Plan = unchanged
	}
}

func (r *proDatabaseResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	subID, dbID, err := utils.ParseResourceId(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("Expected import ID in format 'subscription_id/db_id', got: %s. Error: %s", req.ID, err.Error()))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), utils.BuildResourceId(subID, dbID))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("subscription_id"), int64(subID))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("db_id"), int64(dbID))...)
}
