package pro

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/RedisLabs/rediscloud-go-api/service/databases"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/utils"
)

// Default RFC1918 private IP ranges used when public_endpoint_access is false
var defaultPrivateIPRanges = []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10"}

// isDefaultSourceIPs checks if the given source IPs match one of the default patterns:
// - RFC1918 private ranges (when public_endpoint_access is false)
// - Public access "0.0.0.0/0" (when public_endpoint_access is true)
// This is used to determine if source_ips should be re-computed when public_endpoint_access changes.
func isDefaultSourceIPs(sourceIPs []*string) bool {
	if len(sourceIPs) == 0 {
		return true
	}

	// Check if it's the default public access pattern
	if len(sourceIPs) == 1 && redis.StringValue(sourceIPs[0]) == "0.0.0.0/0" {
		return true
	}

	// Check if it matches the RFC1918 private ranges
	if len(sourceIPs) == len(defaultPrivateIPRanges) {
		privateIPSet := make(map[string]bool)
		for _, ip := range defaultPrivateIPRanges {
			privateIPSet[ip] = true
		}
		for _, ip := range sourceIPs {
			if !privateIPSet[redis.StringValue(ip)] {
				return false
			}
		}
		return true
	}

	return false
}

func defaultSourceIPsForPublicEndpointAccess(publicAccess *bool) []*string {
	if publicAccess != nil && !*publicAccess {
		return redis.StringSlice(defaultPrivateIPRanges...)
	}
	return []*string{redis.String("0.0.0.0/0")}
}

func ResourceRedisCloudProDatabase() *schema.Resource {
	return &schema.Resource{
		Description:   "Creates database resource within a pro subscription in your Redis Enterprise Cloud Account.",
		CreateContext: resourceRedisCloudProDatabaseCreate,
		ReadContext:   resourceRedisCloudProDatabaseRead,
		UpdateContext: resourceRedisCloudProDatabaseUpdate,
		DeleteContext: resourceRedisCloudProDatabaseDelete,

		Importer: &schema.ResourceImporter{
			StateContext: func(ctx context.Context, d *schema.ResourceData, meta interface{}) ([]*schema.ResourceData, error) {
				subId, dbId, err := ToDatabaseId(d.Id())
				if err != nil {
					return nil, err
				}
				if err := d.Set("subscription_id", subId); err != nil {
					return nil, err
				}
				if err := d.Set("db_id", dbId); err != nil {
					return nil, err
				}
				d.SetId(utils.BuildResourceId(subId, dbId))
				return []*schema.ResourceData{d}, nil
			},
		},

		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(30 * time.Minute),
			Read:   schema.DefaultTimeout(10 * time.Minute),
			Update: schema.DefaultTimeout(30 * time.Minute),
			Delete: schema.DefaultTimeout(10 * time.Minute),
		},

		CustomizeDiff: customizeDiff(),

		Schema: map[string]*schema.Schema{
			"subscription_id": {
				Description: "Identifier of the pro subscription",
				Type:        schema.TypeInt,
				Required:    true,
				ForceNew:    true,
			},
			"db_id": {
				Description: "Identifier of the database created",
				Type:        schema.TypeInt,
				Computed:    true,
			},
			"name": {
				Description:      "A meaningful name to identify the database",
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringLenBetween(0, 40)),
			},
			"protocol": {
				Description:      "The protocol that will be used to access the database (either ‘redis’ or 'memcached’)",
				Type:             schema.TypeString,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice(databases.ProtocolValues(), false)),
				Optional:         true,
				ForceNew:         true,
				Default:          "redis",
			},
			"memory_limit_in_gb": {
				Description:  "(Deprecated) Maximum memory usage for this specific database",
				Type:         schema.TypeFloat,
				Optional:     true,
				Computed:     true,
				ExactlyOneOf: []string{"memory_limit_in_gb", "dataset_size_in_gb"},
			},
			"dataset_size_in_gb": {
				Description:  "Maximum amount of data in the dataset for this specific database in GB",
				Type:         schema.TypeFloat,
				Optional:     true,
				Computed:     true,
				ExactlyOneOf: []string{"memory_limit_in_gb", "dataset_size_in_gb"},
			},
			"redis_version": {
				Description: "Defines the requested Redis database version. If omitted, the Redis version will be set to the default version. Use `redis_version_actual` to get the version on which the database is running.",
				Type:        schema.TypeString,
				Optional:    true,
				//TODO(TF3.0) drop Computed and stop writing redis_version from Read — makes the field write-only-by-convention (no plugin-framework migration), so state only ever holds what the user wrote in config and auto-upgrades can't drift state. DSF stays to heal state poisoned by older provider versions.
				Computed:         true,
				DiffSuppressFunc: utils.SuppressIfRedisVersionSatisfied,
			},
			"redis_version_actual": {
				Description: "The actual Redis database version",
				Type:        schema.TypeString,
				Computed:    true,
			},
			"support_oss_cluster_api": {
				Description: "Support Redis open-source (OSS) Cluster API",
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
			},
			"resp_version": {
				Description: "The database's RESP version",
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
			},
			"external_endpoint_for_oss_cluster_api": {
				Description: "Should use the external endpoint for open-source (OSS) Cluster API",
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
			},
			"data_persistence": {
				Description: "Rate of database data persistence (in persistent storage)",
				Type:        schema.TypeString,
				Optional:    true,
				Default:     "none",
			},
			"data_eviction": {
				Description: "(Optional) The data items eviction policy (either: 'allkeys-lru', 'allkeys-lfu', 'allkeys-random', 'volatile-lru', 'volatile-lfu', 'volatile-random', 'volatile-ttl' or 'noeviction'. Default: 'volatile-lru')",
				Type:        schema.TypeString,
				Optional:    true,
				Default:     "volatile-lru",
			},
			"replication": {
				Description: "Databases replication",
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     true,
			},
			"throughput_measurement_by": {
				Description:      "Throughput measurement method, (either ‘number-of-shards’ or ‘operations-per-second’)",
				Type:             schema.TypeString,
				Required:         true,
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{"number-of-shards", "operations-per-second"}, false)),
			},
			"throughput_measurement_value": {
				Description: "Throughput value (as applies to selected measurement method)",
				Type:        schema.TypeInt,
				Required:    true,
			},
			"average_item_size_in_bytes": {
				Description: "Relevant only to ram-and-flash clusters. Estimated average size (measured in bytes) of the items stored in the database",
				Type:        schema.TypeInt,
				Optional:    true,
				// Setting default to 0 so that the hash func produces the same hash when this field is not
				// specified. SDK's catch-all issue around this: https://github.com/hashicorp/terraform-plugin-sdk/issues/261
				Default:       0,
				ConflictsWith: []string{"ram_percentage"},
				Deprecated:    "Configure `ram_percentage` instead. This attribute will be removed in the next major version of the provider.",
			},
			"ram_percentage": {
				Description:   "Relevant only to ram-and-flash subscriptions. The percentage of data to be stored in RAM",
				Type:          schema.TypeInt,
				Optional:      true,
				Computed:      true,
				Default:       nil,
				ValidateFunc:  validation.IntBetween(0, 100),
				ConflictsWith: []string{"average_item_size_in_bytes"},
			},
			"password": {
				Description: "Password used to access the database. If omitted (and enable_passwordless is false), a random password will be generated automatically. Cannot be used together with enable_passwordless",
				Type:        schema.TypeString,
				Optional:    true,
				Sensitive:   true,
				Computed:    true,
			},
			"enable_passwordless": {
				Description: "When 'true', the database is configured without a password. Only valid when the subscription has public_endpoint_access disabled. Cannot be used together with password. Default: 'false'",
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
			},
			"public_endpoint": {
				Description: "Public endpoint to access the database",
				Type:        schema.TypeString,
				Computed:    true,
			},
			"private_endpoint": {
				Description: "Private endpoint to access the database",
				Type:        schema.TypeString,
				Computed:    true,
			},
			"client_ssl_certificate": {
				Description: "SSL certificate to authenticate user connections",
				Type:        schema.TypeString,
				Optional:    true,
				Default:     "",
			},
			"client_tls_certificates": {
				Description: "TLS certificates to authenticate user connections",
				Type:        schema.TypeList,
				Optional:    true,
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
				ConflictsWith: []string{"client_ssl_certificate"},
			},
			"periodic_backup_path": {
				Description:   "Path that will be used to store database backup files",
				Type:          schema.TypeString,
				Optional:      true,
				Default:       "",
				ConflictsWith: []string{"remote_backup"},
				Deprecated:    "Use `remote_backup` block instead",
			},
			"replica_of": {
				Description: "Set of Redis database URIs, in the format `redis://user:password@host:port`, that this database will be a replica of. If the URI provided is Redis Labs Cloud instance, only host and port should be provided",
				Type:        schema.TypeSet,
				Optional:    true,
				Elem: &schema.Schema{
					Type:             schema.TypeString,
					ValidateDiagFunc: validation.ToDiagFunc(validation.IsURLWithScheme([]string{"redis"})),
				},
			},
			"alert": {
				Description: "Set of alerts to enable on the database",
				Type:        schema.TypeSet,
				Optional:    true,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"name": {
							Description:      "Alert name",
							Type:             schema.TypeString,
							Required:         true,
							ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice(databases.AlertNameValues(), false)),
						},
						"value": {
							Description: "Alert value",
							Type:        schema.TypeInt,
							Required:    true,
						},
					},
				},
			},
			"query_performance_factor": {
				Description: "Query performance factor for this specific database",
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				//Default: "Standard", Todo add in 3.0.0 release, as it is a breaking change. Previously not set by default when removed from .tf file, only default value given on creation, by API
				DiffSuppressFunc: func(k, old, new string, d *schema.ResourceData) bool {
					return strings.EqualFold(old, new)
				},
			},
			"modules": {
				Description: "Modules to be provisioned in the database. Note: NOT supported for Redis 8.0 and higher as modules are bundled by default.",
				Type:        schema.TypeSet,
				// In TF <0.12 List of objects is not supported, so we need to opt in to use this old behaviour.
				ConfigMode: schema.SchemaConfigModeAttr,
				Optional:   true,
				// The API doesn't allow updating/delete modules. Unless we recreate the database.
				ForceNew:         true,
				MinItems:         1,
				DiffSuppressFunc: modulesDiffSuppressFunc,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"name": {
							Description: "Name of the module to enable",
							Type:        schema.TypeString,
							ForceNew:    true,
							Required:    true,
						},
					},
				},
			},
			"source_ips": {
				Description: "Set of CIDR addresses to allow access to the database",
				Type:        schema.TypeSet,
				Optional:    true,
				Computed:    true,
				MinItems:    1,
				Elem: &schema.Schema{
					Type:             schema.TypeString,
					ValidateDiagFunc: validation.ToDiagFunc(validation.IsCIDR),
				},
			},
			"hashing_policy": {
				Description: "Ordered list of regular expression rules to shard the database by. Omit, set to null, or use an empty list to preserve an existing policy. To restore Standard regex hashing, configure the built-in pair explicitly. Changing the policy can delete all existing database data, even during an in-place Terraform update. See https://redis.io/docs/latest/operate/rc/databases/configuration/clustering/",
				Type:        schema.TypeList,
				Optional:    true,
				Computed:    true,
				Elem: &schema.Schema{
					Type: schema.TypeString,
					// Can't check that these are valid regex rules as the service wants something like `(?<tag>.*)`
					// which isn't a valid Go regex
				},
			},
			"enable_tls": {
				Description: "Use TLS for authentication",
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
			},
			"enable_default_user": {
				Description: "When 'true', enables connecting to the database with the 'default' user. Default: 'true'",
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     true,
			},
			"auto_minor_version_upgrade": {
				Description: "Automatically upgrades the database to newer minor versions within the same major release. Applies to version 8.4 and above. Default: 'true'",
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     true,
			},
			"port": {
				Description:      "TCP port on which the database is available",
				Type:             schema.TypeInt,
				ValidateDiagFunc: validation.ToDiagFunc(validation.IntBetween(10000, 19999)),
				Optional:         true,
				ForceNew:         true,
			},
			"remote_backup": {
				Description:   "An object that specifies the backup options for the database",
				Type:          schema.TypeList,
				Optional:      true,
				MaxItems:      1,
				ConflictsWith: []string{"periodic_backup_path"},
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"interval": {
							Description:      "Defines the frequency of the automatic backup",
							Type:             schema.TypeString,
							Required:         true,
							ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice(databases.BackupIntervals(), false)),
						},
						"time_utc": {
							Description:      "Defines the hour automatic backups are made - only applicable when interval is `every-12-hours` or `every-24-hours`",
							Type:             schema.TypeString,
							Optional:         true,
							ValidateDiagFunc: utils.IsTime(),
							DiffSuppressFunc: skipDiffIfIntervalIs12And12HourTimeDiff,
						},
						"storage_type": {
							Description:      "Defines the provider of the storage location",
							Type:             schema.TypeString,
							Required:         true,
							ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice(databases.BackupStorageTypes(), false)),
						},
						"storage_path": {
							Description: "Defines a URI representing the backup storage location",
							Type:        schema.TypeString,
							Required:    true,
						},
					},
				},
			},
			"tags": {
				Description: "Tags for database management",
				Type:        schema.TypeMap,
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
				Optional:         true,
				ValidateDiagFunc: ValidateTagsfunc,
			},
		},
	}
}

func resourceRedisCloudProDatabaseCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	api := meta.(*client.ApiClient)
	timeout := d.Timeout(schema.TimeoutCreate)

	subId := *utils.GetInt(d, "subscription_id")
	utils.SubscriptionMutex.Lock(subId)

	createModules := make([]*databases.Module, 0)
	modules := d.Get("modules").(*schema.Set)
	for _, module := range modules.List() {
		moduleMap := module.(map[string]interface{})

		modName := moduleMap["name"].(string)

		createModule := &databases.Module{
			Name: redis.String(modName),
		}

		createModules = append(createModules, createModule)
	}

	createAlerts := make([]*databases.Alert, 0)
	alerts := d.Get("alert").(*schema.Set)
	for _, alert := range alerts.List() {
		alertMap := alert.(map[string]interface{})

		alertName := alertMap["name"].(string)
		alertValue := alertMap["value"].(int)

		createAlert := &databases.Alert{
			Name:  redis.String(alertName),
			Value: redis.Int(alertValue),
		}

		createAlerts = append(createAlerts, createAlert)
	}

	createDatabase := databases.CreateDatabase{
		Name:                 utils.GetString(d, "name"),
		Protocol:             utils.GetString(d, "protocol"),
		SupportOSSClusterAPI: utils.GetBool(d, "support_oss_cluster_api"),
		DataPersistence:      utils.GetString(d, "data_persistence"),
		DataEvictionPolicy:   utils.GetString(d, "data_eviction"),
		Replication:          utils.GetBool(d, "replication"),
		SourceIP:             utils.SetToStringSlice(d.Get("source_ips").(*schema.Set)),
		ThroughputMeasurement: &databases.CreateThroughputMeasurement{
			By:    utils.GetString(d, "throughput_measurement_by"),
			Value: utils.GetInt(d, "throughput_measurement_value"),
		},
		Modules:      createModules,
		Alerts:       createAlerts,
		RemoteBackup: BuildBackupPlan(d.Get("remote_backup").([]interface{}), d.Get("periodic_backup_path")),
	}

	if rules, isConfigured := configuredHashingPolicy(d); isConfigured && len(rules) > 0 {
		shardingType := databases.ShardingTypeCustomRegexRules
		if isDefaultRegexRules(rules) {
			shardingType = databases.ShardingTypeDefaultRegexRules
		}
		createDatabase.ShardingType = redis.String(shardingType)
	}

	utils.SetStringIfNotEmpty(d, "query_performance_factor", func(s *string) {
		createDatabase.QueryPerformanceFactor = s
	})

	utils.SetStringIfNotEmpty(d, "redis_version", func(s *string) {
		createDatabase.RedisVersion = s
	})

	// Warn if modules are explicitly configured for Redis 8.0+
	var diags diag.Diagnostics
	redisVersion := d.Get("redis_version").(string)
	if ShouldWarnRedis8Modules(redisVersion, len(createModules) > 0) {
		diags = append(diags, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "Modules are bundled by default in Redis 8.0+",
			Detail:   fmt.Sprintf("The 'modules' block is deprecated for Redis %s and later versions, as modules (RediSearch, RedisJSON, RedisBloom, RedisTimeSeries) are bundled by default. You should remove the 'modules' block from your configuration.", redisVersion),
		})
	}

	utils.SetStringIfNotEmpty(d, "password", func(s *string) {
		createDatabase.Password = s
	})
	// If passwordless is enabled, explicitly send empty password
	if d.Get("enable_passwordless").(bool) {
		createDatabase.Password = redis.String("")
	}

	utils.SetIntIfPositive(d, "average_item_size_in_bytes", func(i *int) {
		createDatabase.AverageItemSizeInBytes = i
	})

	utils.SetIntIfPositive(d, "ram_percentage", func(i *int) {
		createDatabase.RamPercentage = i
	})

	utils.SetFloat64(d, "dataset_size_in_gb", func(f *float64) {
		createDatabase.DatasetSizeInGB = f
	})

	utils.SetFloat64(d, "memory_limit_in_gb", func(f *float64) {
		createDatabase.MemoryLimitInGB = f
	})

	utils.SetInt(d, "port", func(i *int) {
		createDatabase.PortNumber = i
	})

	utils.SetStringIfNotEmpty(d, "resp_version", func(s *string) {
		createDatabase.RespVersion = s
	})

	createDatabase.AutoMinorVersionUpgrade = redis.Bool(d.Get("auto_minor_version_upgrade").(bool))

	// Confirm sub is ready to accept a db request
	if err := utils.WaitForSubscriptionToBeActive(ctx, subId, api, timeout); err != nil {
		utils.SubscriptionMutex.Unlock(subId)
		return append(diags, diag.FromErr(err)...)
	}
	// Default-pattern values must match the post-create update's subscription
	// policy before create; otherwise the initial request could be wider.
	if len(createDatabase.SourceIP) > 0 && isDefaultSourceIPs(createDatabase.SourceIP) {
		subscription, err := api.Client.Subscription.Get(ctx, subId)
		if err != nil {
			utils.SubscriptionMutex.Unlock(subId)
			return append(diags, diag.FromErr(err)...)
		}
		if subscription.PublicEndpointAccess == nil {
			utils.SubscriptionMutex.Unlock(subId)
			return append(diags, diag.Errorf("cannot determine subscription public endpoint access before database creation")...)
		}
		if *subscription.PublicEndpointAccess && len(createDatabase.SourceIP) > 1 {
			utils.SubscriptionMutex.Unlock(subId)
			return append(diags, diag.Errorf("private default source CIDRs conflict with public endpoint access; create would widen access")...)
		}
		createDatabase.SourceIP = defaultSourceIPsForPublicEndpointAccess(subscription.PublicEndpointAccess)
	}

	dbId, err := api.Client.Database.Create(ctx, subId, createDatabase)
	if err != nil {
		utils.SubscriptionMutex.Unlock(subId)
		return append(diags, diag.FromErr(err)...)
	}

	d.SetId(utils.BuildResourceId(subId, dbId))

	// Confirm db + sub active status
	if err := utils.WaitForDatabaseToBeActive(ctx, subId, dbId, api, timeout); err != nil {
		utils.SubscriptionMutex.Unlock(subId)
		return append(diags, diag.FromErr(err)...)
	}
	if err := utils.WaitForSubscriptionToBeActive(ctx, subId, api, timeout); err != nil {
		utils.SubscriptionMutex.Unlock(subId)
		return append(diags, diag.FromErr(err)...)
	}

	// Apply settings that the database creation API does not expose.
	// Keep the shared Update path even when the database already uses the configured
	// built-in regex rules. Reapplying that pair leaves hashing unchanged and keeps
	// the creation flow uniform.
	utils.SubscriptionMutex.Unlock(subId)
	updateDiags := resourceRedisCloudProDatabaseUpdateWithTimeout(ctx, d, meta, timeout)
	return append(diags, updateDiags...)
}

func resourceRedisCloudProDatabaseRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	return resourceRedisCloudProDatabaseReadWithTimeout(ctx, d, meta, d.Timeout(schema.TimeoutRead))
}

func resourceRedisCloudProDatabaseReadWithTimeout(ctx context.Context, d *schema.ResourceData, meta interface{}, timeout time.Duration) diag.Diagnostics {
	api := meta.(*client.ApiClient)

	var diags diag.Diagnostics

	subId, dbId, err := ToDatabaseId(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}

	// We are not importing this resource, so we can read the subscription_id defined in this resource.
	if subId == 0 {
		subId = d.Get("subscription_id").(int)
	}

	db, err := api.Client.Database.Get(ctx, subId, dbId)
	if err != nil {
		notFound := &databases.NotFound{}
		if errors.As(err, &notFound) {
			d.SetId("")
			return diags
		}
		return diag.FromErr(err)
	}

	if err := d.Set("db_id", redis.IntValue(db.ID)); err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set("name", redis.StringValue(db.Name)); err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set("protocol", redis.StringValue(db.Protocol)); err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set("support_oss_cluster_api", redis.BoolValue(db.SupportOSSClusterAPI)); err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set("resp_version", redis.StringValue(db.RespVersion)); err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set("data_persistence", redis.StringValue(db.DataPersistence)); err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set("data_eviction", redis.StringValue(db.DataEvictionPolicy)); err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set("replication", redis.BoolValue(db.Replication)); err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set("throughput_measurement_by", redis.StringValue(db.ThroughputMeasurement.By)); err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set("throughput_measurement_value", redis.IntValue(db.ThroughputMeasurement.Value)); err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set("public_endpoint", redis.StringValue(db.PublicEndpoint)); err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set("private_endpoint", redis.StringValue(db.PrivateEndpoint)); err != nil {
		return diag.FromErr(err)
	}

	if db.QueryPerformanceFactor != nil {
		if err := d.Set("query_performance_factor", redis.StringValue(db.QueryPerformanceFactor)); err != nil {
			return diag.FromErr(err)
		}
	}

	if db.RedisVersion != nil {
		if err := d.Set("redis_version_actual", redis.StringValue(db.RedisVersion)); err != nil {
			return diag.FromErr(err)
		}
		_, inState := d.GetOk("redis_version")

		if !inState {
			if err := d.Set("redis_version", redis.StringValue(db.RedisVersion)); err != nil {
				return diag.FromErr(err)
			}
		}

	}

	// For Redis 8.0+, modules are bundled by default and returned by the API
	// Only set modules in state if they were explicitly defined in the config
	redisVersion := redis.StringValue(db.RedisVersion)
	if ShouldSuppressModuleDiffsForRedis8(redisVersion) {
		// Only set modules if they were explicitly configured by the user
		if _, ok := d.GetOk("modules"); ok {
			if err := d.Set("modules", FlattenModules(db.Modules)); err != nil {
				return diag.FromErr(err)
			}
		}
	} else {
		// For Redis < 8.0, always set modules from API response
		if err := d.Set("modules", FlattenModules(db.Modules)); err != nil {
			return diag.FromErr(err)
		}
	}

	if err := d.Set("alert", FlattenAlerts(db.Alerts)); err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set("average_item_size_in_bytes", d.Get("average_item_size_in_bytes").(int)); err != nil {
		return diag.FromErr(err)
	}

	if db.RamPercentage != nil {
		if err := d.Set("ram_percentage", redis.IntValue(db.RamPercentage)); err != nil {
			return diag.FromErr(err)
		}
	}

	if err := d.Set("external_endpoint_for_oss_cluster_api",
		d.Get("external_endpoint_for_oss_cluster_api").(bool)); err != nil {
		return diag.FromErr(err)
	}

	// To prevent both fields being included in API requests, only one of these two fields should be set in the state
	// Only add `dataset_size_in_gb` to the state if `memory_limit_in_gb` is not already in the state
	if _, inState := d.GetOk("memory_limit_in_gb"); !inState {
		if err := d.Set("dataset_size_in_gb", redis.Float64Value(db.DatasetSizeInGB)); err != nil {
			return diag.FromErr(err)
		}
	}

	// Likewise, only add `memory_limit_in_gb` to the state if `dataset_size_in_gb` is not already in the state
	if _, inState := d.GetOk("dataset_size_in_gb"); !inState {
		if err := d.Set("memory_limit_in_gb", redis.Float64Value(db.MemoryLimitInGB)); err != nil {
			return diag.FromErr(err)
		}
	}

	password := d.Get("password").(string)
	passwordless := false
	if db.Security != nil && redis.StringValue(db.Protocol) == "redis" {
		// Only db with the "redis" protocol returns the password.
		password = redis.StringValue(db.Security.Password)
		// Detect passwordless: API returns empty password for passwordless databases
		passwordless = db.Security.Password != nil && *db.Security.Password == ""
	}

	if err := d.Set("password", password); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set("enable_passwordless", passwordless); err != nil {
		return diag.FromErr(err)
	}

	// Handle source_ips - read from API but apply defaults based on public_endpoint_access
	// when API returns empty or default values
	sourceIPs := redis.StringSliceValue(db.Security.SourceIPs...)

	// Convert to []*string to use with isDefaultSourceIPs helper
	sourceIPsPtrs := make([]*string, len(sourceIPs))
	for i, ip := range sourceIPs {
		sourceIPsPtrs[i] = redis.String(ip)
	}

	// Check if user has configured a custom (non-default) value in state
	currentStateSourceIPs := utils.SetToStringSlice(d.Get("source_ips").(*schema.Set))
	stateHasCustomValue := !isDefaultSourceIPs(currentStateSourceIPs)

	// If API returned empty or defaults, but user has a custom value configured, preserve it
	if (len(sourceIPs) == 0 || isDefaultSourceIPs(sourceIPsPtrs)) && stateHasCustomValue {
		sourceIPs = redis.StringSliceValue(currentStateSourceIPs...)
	} else if len(sourceIPs) == 0 || isDefaultSourceIPs(sourceIPsPtrs) {
		// No custom value - ensure defaults match current public_endpoint_access setting
		// Wait for subscription to be fully active to ensure we have the latest state
		if err := utils.WaitForSubscriptionToBeActive(ctx, subId, api, timeout); err != nil {
			return diag.FromErr(err)
		}
		subscription, err := api.Client.Subscription.Get(ctx, subId)
		if err != nil {
			return diag.FromErr(err)
		}

		if subscription.PublicEndpointAccess != nil && !*subscription.PublicEndpointAccess {
			sourceIPs = defaultPrivateIPRanges
		} else {
			sourceIPs = []string{"0.0.0.0/0"}
		}
	}

	if err := d.Set("source_ips", sourceIPs); err != nil {
		return diag.FromErr(err)
	}

	// hashing_policy is Optional+Computed. Terraform does not supply configuration
	// during a standalone refresh, so the current state or planned value determines
	// how the API's built-in Standard rules are represented.
	//
	// A nonempty policy keeps the built-in pair explicit. This preserves a pair
	// supplied in configuration and prevents a recurring diff. Omitting the policy
	// or setting it to null preserves an existing policy, including an explicit pair.
	//
	// With no current policy, including an import or creation without configured
	// rules, represent Standard as []. Custom rules returned by the API are always
	// retained, including when configuration omits the policy or supplies null or [].
	//
	// Redis OSS hashing also has an empty policy. The length check below controls
	// only whether to retain the built-in pair. An empty list cannot identify the
	// database's actual hashing mode.
	policy := d.Get("hashing_policy").([]interface{})
	if err := d.Set("hashing_policy", flattenRegexRules(db.Clustering.RegexRules, len(policy) > 0)); err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set("enable_tls", redis.Bool(*db.Security.EnableTls)); err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set("enable_default_user", redis.Bool(*db.Security.EnableDefaultUser)); err != nil {
		return diag.FromErr(err)
	}

	autoMinorVersionUpgrade := true
	if db.AutoMinorVersionUpgrade != nil {
		autoMinorVersionUpgrade = redis.BoolValue(db.AutoMinorVersionUpgrade)
	}
	if err := d.Set("auto_minor_version_upgrade", autoMinorVersionUpgrade); err != nil {
		return diag.FromErr(err)
	}

	tlsAuthEnabled := *db.Security.TLSClientAuthentication
	if err := utils.ApplyCertificateHints(tlsAuthEnabled, d); err != nil {
		return diag.FromErr(err)
	}

	if err := d.Set("remote_backup", FlattenBackupPlan(db.Backup, d.Get("remote_backup").([]interface{}), d.Get("periodic_backup_path").(string))); err != nil {
		return diag.FromErr(err)
	}

	if db.QueryPerformanceFactor != nil {
		if err := d.Set("query_performance_factor", redis.StringValue(db.QueryPerformanceFactor)); err != nil {
			return diag.FromErr(err)
		}
	}

	if err := ReadTags(ctx, api, subId, dbId, d); err != nil {
		return diag.FromErr(err)
	}

	return diags
}

func resourceRedisCloudProDatabaseDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	// use the meta value to retrieve your client from the provider configure method
	api := meta.(*client.ApiClient)
	timeout := d.Timeout(schema.TimeoutDelete)

	var diags diag.Diagnostics
	subId := d.Get("subscription_id").(int)

	_, dbId, err := ToDatabaseId(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}

	utils.SubscriptionMutex.Lock(subId)
	defer utils.SubscriptionMutex.Unlock(subId)

	// Confirm sub + db are ready to accept a db request
	if err := utils.WaitForSubscriptionToBeActive(ctx, subId, api, timeout); err != nil {
		return diag.FromErr(err)
	}
	if err := utils.WaitForDatabaseToBeActive(ctx, subId, dbId, api, timeout); err != nil {
		return diag.FromErr(err)
	}

	if err := api.Client.Database.Delete(ctx, subId, dbId); err != nil {
		return diag.FromErr(err)
	}

	if err := utils.WaitForSubscriptionToBeActive(ctx, subId, api, timeout); err != nil {
		return diag.FromErr(err)
	}

	return diags
}

func resourceRedisCloudProDatabaseUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	return resourceRedisCloudProDatabaseUpdateWithTimeout(ctx, d, meta, d.Timeout(schema.TimeoutUpdate))
}

func resourceRedisCloudProDatabaseUpdateWithTimeout(ctx context.Context, d *schema.ResourceData, meta interface{}, timeout time.Duration) diag.Diagnostics {
	api := meta.(*client.ApiClient)
	var diags diag.Diagnostics

	_, dbId, err := ToDatabaseId(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}

	subId := d.Get("subscription_id").(int)
	utils.SubscriptionMutex.Lock(subId)

	// If the recommended approach is taken and there are 0 alerts, a nil-slice value is sent to the UpdateDatabase
	// constructor. We instead want a non-nil (but zero length) slice to be passed forward.
	//goland:noinspection GoPreferNilSlice
	alerts := []*databases.Alert{}

	for _, alert := range d.Get("alert").(*schema.Set).List() {
		dbAlert := alert.(map[string]interface{})

		alerts = append(alerts, &databases.Alert{
			Name:  redis.String(dbAlert["name"].(string)),
			Value: redis.Int(dbAlert["value"].(int)),
		})
	}

	update := databases.UpdateDatabase{
		Name:                 utils.GetString(d, "name"),
		SupportOSSClusterAPI: utils.GetBool(d, "support_oss_cluster_api"),
		Replication:          utils.GetBool(d, "replication"),
		ThroughputMeasurement: &databases.UpdateThroughputMeasurement{
			By:    utils.GetString(d, "throughput_measurement_by"),
			Value: utils.GetInt(d, "throughput_measurement_value"),
		},

		DataPersistence:         utils.GetString(d, "data_persistence"),
		DataEvictionPolicy:      utils.GetString(d, "data_eviction"),
		SourceIP:                utils.SetToStringSlice(d.Get("source_ips").(*schema.Set)),
		Alerts:                  &alerts,
		RemoteBackup:            BuildBackupPlan(d.Get("remote_backup").([]interface{}), d.Get("periodic_backup_path")),
		EnableDefaultUser:       utils.GetBool(d, "enable_default_user"),
		AutoMinorVersionUpgrade: utils.GetBool(d, "auto_minor_version_upgrade"),
	}

	// One of the following fields must be set, validation is handled in the schema (ExactlyOneOf)
	if v, ok := d.GetOk("dataset_size_in_gb"); ok {
		update.DatasetSizeInGB = redis.Float64(v.(float64))
	} else {
		if v, ok := d.GetOk("memory_limit_in_gb"); ok {
			update.MemoryLimitInGB = redis.Float64(v.(float64))
		}
	}

	// Handle source_ips defaults based on subscription's public_endpoint_access setting:
	// - When public_endpoint_access=true and source_ips is default: set to ["0.0.0.0/0"]
	// - When public_endpoint_access=false and source_ips is default: set to RFC1918 private ranges
	// This ensures that when public_endpoint_access changes, the source_ips are updated accordingly
	// (unless the user has explicitly set custom source_ips)
	sourceIPs := utils.SetToStringSlice(d.Get("source_ips").(*schema.Set))
	if isDefaultSourceIPs(sourceIPs) {
		// Fetch subscription to check public_endpoint_access setting
		subscription, err := api.Client.Subscription.Get(ctx, subId)
		if err != nil {
			utils.SubscriptionMutex.Unlock(subId)
			return diag.FromErr(err)
		}

		// Set defaults based on public_endpoint_access
		if subscription.PublicEndpointAccess != nil && !*subscription.PublicEndpointAccess {
			// Public access blocked: default to RFC1918 private ranges
			update.SourceIP = make([]*string, len(defaultPrivateIPRanges))
			for i, cidr := range defaultPrivateIPRanges {
				update.SourceIP[i] = redis.String(cidr)
			}
		} else {
			// Public access allowed: default to public access
			update.SourceIP = []*string{redis.String("0.0.0.0/0")}
		}
	}

	queryPerformanceFactor := d.Get("query_performance_factor").(string)
	if queryPerformanceFactor != "" {
		update.QueryPerformanceFactor = redis.String(queryPerformanceFactor)
	}

	if d.Get("enable_passwordless").(bool) {
		update.Password = redis.String("")
	} else if d.Get("password").(string) != "" {
		update.Password = redis.String(d.Get("password").(string))
	} else if d.HasChange("enable_passwordless") {
		// Transitioning from passwordless to password-protected without providing a password.
		// The user must provide a password explicitly since the API cannot auto-generate one during update.
		utils.SubscriptionMutex.Unlock(subId)
		return append(diags, diag.Errorf("when disabling passwordless mode, you must provide a 'password'")...)
	}
	// else: neither field changed — leave update.Password nil so the API keeps the existing value.
	utils.SetIntIfPositive(d, "ram_percentage", func(i *int) {
		update.RamPercentage = i
	})
	update.ReplicaOf = utils.SetToStringSlice(d.Get("replica_of").(*schema.Set))
	if update.ReplicaOf == nil {
		update.ReplicaOf = make([]*string, 0)
	}

	// The cert validation is done by the API (HTTP 400 is returned if it's invalid).
	clientSSLCertificate := d.Get("client_ssl_certificate").(string)
	clientTLSCertificates := utils.InterfaceToStringSlice(d.Get("client_tls_certificates").([]interface{}))
	enableTLS := d.Get("enable_tls").(bool)
	if enableTLS {
		update.EnableTls = redis.Bool(enableTLS)
		if clientSSLCertificate != "" {
			update.ClientSSLCertificate = redis.String(clientSSLCertificate)

			// If the user has enableTls=true and provided an SSL certificate, we want to scrub any TLS certificates
			update.ClientTLSCertificates = &[]*string{}
		}
		update.ClientTLSCertificates = &clientTLSCertificates
	} else {
		// mTLS (backward compatibility): enable_tls=false, non-empty client_ssl_certificate.
		if clientSSLCertificate != "" {
			update.ClientSSLCertificate = redis.String(clientSSLCertificate)
		} else if len(clientTLSCertificates) > 0 {
			utils.SubscriptionMutex.Unlock(subId)
			return append(diags, diag.Errorf("TLS certificates may not be provided while enable_tls is false")...)
		} else {
			// Default: enable_tls=false, client_ssl_certificate=""
			update.EnableTls = redis.Bool(enableTLS)
		}
	}

	// A nonempty computed policy can come from state even when configuration omits it.
	// Send configured rules only during creation or a planned policy change because
	// changing regexRules can flush a sharded database.
	if d.IsNewResource() || d.HasChange("hashing_policy") {
		if configuredRules, isConfigured := configuredHashingPolicy(d); isConfigured && len(configuredRules) > 0 {
			// Planned values preserve individual rules excluded by lifecycle.ignore_changes.
			plannedRules := d.Get("hashing_policy").([]interface{})
			update.RegexRules = utils.InterfaceToStringSlice(plannedRules)
		}
	}

	backupPath := d.Get("periodic_backup_path").(string)
	if backupPath != "" {
		update.PeriodicBackupPath = redis.String(backupPath)
	}

	update.UseExternalEndpointForOSSClusterAPI = redis.Bool(d.Get("external_endpoint_for_oss_cluster_api").(bool))

	respVersion := d.Get("resp_version").(string)
	if respVersion != "" {
		update.RespVersion = redis.String(respVersion)
	}

	// Warn if modules are explicitly configured for Redis 8.0+
	redisVersion := d.Get("redis_version").(string)
	modules := d.Get("modules").(*schema.Set)
	if ShouldWarnRedis8Modules(redisVersion, modules.Len() > 0) {
		diags = append(diags, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "Modules are bundled by default in Redis 8.0+",
			Detail:   fmt.Sprintf("The 'modules' block is deprecated for Redis %s and later versions, as modules (RediSearch, RedisJSON, RedisBloom, RedisTimeSeries) are bundled by default. You should remove the 'modules' block from your configuration.", redisVersion),
		})
	}

	// Confirm sub + db are ready to accept a db request
	if err := utils.WaitForSubscriptionToBeActive(ctx, subId, api, timeout); err != nil {
		utils.SubscriptionMutex.Unlock(subId)
		return append(diags, diag.FromErr(err)...)
	}
	if err := utils.WaitForDatabaseToBeActive(ctx, subId, dbId, api, timeout); err != nil {
		utils.SubscriptionMutex.Unlock(subId)
		return append(diags, diag.FromErr(err)...)
	}
	actualRedisVersion := d.Get("redis_version_actual")
	// if redis_version has changed, then upgrade first
	if d.HasChange("redis_version") {
		// if we have just created the database, it will detect an upgrade unnecessarily
		originalVersion, newVersion := d.GetChange("redis_version")

		// if either version is blank, it could attempt to upgrade unnecessarily.
		// only upgrade when a known version goes to another known version
		//TODO(TF3.0) once redis_version goes write-only-by-convention (Computed dropped, not written from Read), drop the actualRedisVersion guard — DSF already makes it unreachable in normal operation. Kept today as belt-and-suspenders against DSF regressions.
		if originalVersion.(string) != "" && newVersion.(string) != "" && actualRedisVersion != newVersion.(string) {
			if upgradeDiags, unlocked := upgradeRedisVersion(ctx, api, subId, dbId, newVersion.(string), timeout); upgradeDiags != nil {
				if !unlocked {
					utils.SubscriptionMutex.Unlock(subId)
				}
				return append(diags, upgradeDiags...)
			}
		}
	}

	// Confirm db + sub active status

	if err := api.Client.Database.Update(ctx, subId, dbId, update); err != nil {
		utils.SubscriptionMutex.Unlock(subId)
		return append(diags, diag.FromErr(err)...)
	}

	// Confirm db + sub active status
	if err := utils.WaitForDatabaseToBeActive(ctx, subId, dbId, api, timeout); err != nil {
		utils.SubscriptionMutex.Unlock(subId)
		return append(diags, diag.FromErr(err)...)
	}
	if err := utils.WaitForSubscriptionToBeActive(ctx, subId, api, timeout); err != nil {
		utils.SubscriptionMutex.Unlock(subId)
		return append(diags, diag.FromErr(err)...)
	}

	// The Tags API is synchronous so we shouldn't have to wait for anything
	if err := WriteTags(ctx, api, subId, dbId, d); err != nil {
		return append(diags, diag.FromErr(err)...)
	}

	utils.SubscriptionMutex.Unlock(subId)
	readDiags := resourceRedisCloudProDatabaseReadWithTimeout(ctx, d, meta, timeout)
	return append(diags, readDiags...)
}

func upgradeRedisVersion(ctx context.Context, api *client.ApiClient, subId int, dbId int, newVersion string, timeout time.Duration) (diag.Diagnostics, bool) {
	log.Printf("[INFO] Requesting Redis version change to %s...", newVersion)

	upgrade := databases.UpgradeRedisVersion{
		TargetRedisVersion: redis.String(newVersion),
	}

	if err := api.Client.Database.UpgradeRedisVersion(ctx, subId, dbId, upgrade); err != nil {
		utils.SubscriptionMutex.Unlock(subId)
		return diag.Errorf("failed to change Redis version to %s: %v", newVersion, err), true
	}

	log.Printf("[INFO] Redis version change request to %s accepted by API", newVersion)

	if err := utils.WaitForDatabaseToBeActive(ctx, subId, dbId, api, timeout); err != nil {
		utils.SubscriptionMutex.Unlock(subId)
		return diag.FromErr(err), true
	}

	if err := utils.WaitForSubscriptionToBeActive(ctx, subId, api, timeout); err != nil {
		utils.SubscriptionMutex.Unlock(subId)
		return diag.FromErr(err), true
	}

	return nil, false
}

func BuildBackupPlan(data interface{}, periodicBackupPath interface{}) *databases.DatabaseBackupConfig {
	var d map[string]interface{}

	switch v := data.(type) {
	case []interface{}:
		if len(v) != 1 {
			if periodicBackupPath == nil {
				return &databases.DatabaseBackupConfig{Active: redis.Bool(false)}
			} else {
				return nil
			}
		}
		d = v[0].(map[string]interface{})
	default:
		d = v.(map[string]interface{})
	}

	config := databases.DatabaseBackupConfig{
		Active:      redis.Bool(true),
		Interval:    redis.String(d["interval"].(string)),
		StorageType: redis.String(d["storage_type"].(string)),
		StoragePath: redis.String(d["storage_path"].(string)),
	}

	if v := d["time_utc"].(string); v != "" {
		config.TimeUTC = redis.String(v)
	}

	return &config
}

func FlattenBackupPlan(backup *databases.Backup, existing []interface{}, periodicBackupPath string) []map[string]interface{} {
	if backup == nil || !redis.BoolValue(backup.Enabled) || periodicBackupPath != "" {
		return nil
	}

	storageType := ""
	if len(existing) == 1 {
		d := existing[0].(map[string]interface{})
		storageType = d["storage_type"].(string)
	}

	return []map[string]interface{}{
		{
			"interval":     redis.StringValue(backup.Interval),
			"time_utc":     redis.StringValue(backup.TimeUTC),
			"storage_type": storageType,
			"storage_path": redis.StringValue(backup.Destination),
		},
	}
}

func ToDatabaseId(id string) (int, int, error) {
	parts := strings.Split(id, "/")

	if len(parts) > 2 {
		return 0, 0, fmt.Errorf("invalid id: %s", id)
	}

	if len(parts) == 1 {
		dbId, err := strconv.Atoi(parts[0])
		if err != nil {
			return 0, 0, err
		}
		return 0, dbId, nil
	}

	subId, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, err
	}

	dbId, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, err
	}

	return subId, dbId, nil
}

func skipDiffIfIntervalIs12And12HourTimeDiff(k, oldValue, newValue string, d *schema.ResourceData) bool {
	// If interval is set to every 12 hours and the `time_utc` is in the afternoon,
	// then the API will return the _morning_ time when queried.
	// `interval` is assumed to be an attribute within the same block as the attribute being diffed.

	parts := strings.Split(k, ".")
	parts[len(parts)-1] = "interval"

	var interval = d.Get(strings.Join(parts, "."))

	if interval != databases.BackupIntervalEvery12Hours {
		return false
	}

	oldTime, err := time.Parse("15:04", oldValue)
	if err != nil {
		return false
	}
	newTime, err := time.Parse("15:04", newValue)
	if err != nil {
		return false
	}

	return oldTime.Minute() == newTime.Minute() && oldTime.Add(12*time.Hour).Hour() == newTime.Hour()
}

func customizeDiff() schema.CustomizeDiffFunc {
	return func(ctx context.Context, diff *schema.ResourceDiff, meta interface{}) error {
		if err := ValidatePasswordlessNotConflicting()(ctx, diff, meta); err != nil {
			return err
		}
		if err := validateModulesForRedis8()(ctx, diff, meta); err != nil {
			return err
		}
		if err := RemoteBackupIntervalSetCorrectly("remote_backup")(ctx, diff, meta); err != nil {
			return err
		}
		return nil
	}
}

// ShouldRejectPasswordlessWithPassword errors if passwordless is enabled and a non-empty password
// is actively being set (passwordChanged=true means it's in the config, not carried from state).
func ShouldRejectPasswordlessWithPassword(enablePasswordless bool, passwordChanged bool, newPassword string) error {
	if !enablePasswordless {
		return nil
	}
	if passwordChanged && newPassword != "" {
		return fmt.Errorf(`"enable_passwordless" cannot be true when "password" is set`)
	}
	return nil
}

// ValidatePasswordlessNotConflicting is a CustomizeDiff that rejects enable_passwordless=true with a
// non-empty password, and clears the planned password when going passwordless.
func ValidatePasswordlessNotConflicting() schema.CustomizeDiffFunc {
	return func(_ context.Context, diff *schema.ResourceDiff, _ interface{}) error {
		enablePasswordless := diff.Get("enable_passwordless").(bool)
		passwordChanged := diff.HasChange("password")
		newPassword := ""
		if passwordChanged {
			_, np := diff.GetChange("password")
			newPassword = np.(string)
		}

		if err := ShouldRejectPasswordlessWithPassword(enablePasswordless, passwordChanged, newPassword); err != nil {
			return err
		}

		// Clear the planned password so the diff shows it being removed.
		if enablePasswordless {
			if err := diff.SetNew("password", ""); err != nil {
				return err
			}
		}

		return nil
	}
}

// ShouldWarnRedis8Modules checks if a warning should be issued for modules in Redis 8.0 or higher
func ShouldWarnRedis8Modules(version string, hasModules bool) bool {
	if !hasModules {
		return false
	}
	// Extract major version (first character before the dot)
	if len(version) > 0 {
		majorVersionStr := strings.Split(version, ".")[0]
		if majorVersion, err := strconv.Atoi(majorVersionStr); err == nil {
			return majorVersion >= 8
		}
	}
	return false
}

// ShouldSuppressModuleDiffsForRedis8 checks if module diffs should be suppressed for Redis 8.0 or higher
// In Redis 8.0+, modules are bundled by default, so we should ignore changes to explicitly configured modules
func ShouldSuppressModuleDiffsForRedis8(version string) bool {
	if len(version) == 0 {
		return false
	}
	majorVersionStr := strings.Split(version, ".")[0]
	if majorVersion, err := strconv.Atoi(majorVersionStr); err == nil {
		return majorVersion >= 8
	}
	return false
}

// modulesDiffSuppressFunc returns a DiffSuppressFunc that suppresses module diffs for Redis 8.0+
// This prevents Terraform from showing module changes as "forces replacement" when upgrading to Redis 8.0+
func modulesDiffSuppressFunc(k, oldValue, newValue string, d *schema.ResourceData) bool {
	redisVersion, ok := d.GetOk("redis_version")
	if !ok {
		return false
	}
	version := redisVersion.(string)
	return ShouldSuppressModuleDiffsForRedis8(version)
}

func validateModulesForRedis8() schema.CustomizeDiffFunc {
	return func(ctx context.Context, diff *schema.ResourceDiff, meta interface{}) error {
		// Check if modules are configured for Redis 8.0+
		redisVersionRaw, ok := diff.GetOk("redis_version")
		if !ok {
			return nil
		}
		redisVersion := redisVersionRaw.(string)

		modulesRaw, ok := diff.GetOk("modules")
		if !ok {
			return nil
		}
		modules := modulesRaw.(*schema.Set)

		if ShouldWarnRedis8Modules(redisVersion, modules.Len() > 0) {
			log.Printf("[WARN] Modules are bundled by default in Redis %s and later versions. The 'modules' block is deprecated for Redis 8.0+ as modules (RediSearch, RedisJSON, RedisBloom, RedisTimeSeries) are bundled by default. You should remove the 'modules' block from your configuration.", redisVersion)
		}

		return nil
	}
}

func RemoteBackupIntervalSetCorrectly(key string) schema.CustomizeDiffFunc {
	// Validate multiple attributes - https://github.com/hashicorp/terraform-plugin-sdk/issues/233

	return func(ctx context.Context, diff *schema.ResourceDiff, i interface{}) error {
		if v, ok := diff.GetOk(key); ok {
			backups := v.([]interface{})
			if len(backups) == 1 {
				v := backups[0].(map[string]interface{})

				interval := v["interval"].(string)
				timeUtc := v["time_utc"].(string)

				if interval != databases.BackupIntervalEvery12Hours && interval != databases.BackupIntervalEvery24Hours && timeUtc != "" {
					return fmt.Errorf("unexpected value at %s.0.time_utc - time_utc can only be set when interval is either %s or %s", key, databases.BackupIntervalEvery24Hours, databases.BackupIntervalEvery12Hours)
				}
			}
		}
		return nil
	}

}
