package provider

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/logging"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/privatelink"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/pro"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/transitgateway"

	rediscloudApi "github.com/RedisLabs/rediscloud-go-api"
)

func init() {
	schema.DescriptionKind = schema.StringMarkdown
}

// NewSdkProvider returns the SDK v2 provider. Resources served by the Plugin Framework
// should be removed from this provider and registered in the framework provider instead.
func NewSdkProvider(version string) func() *schema.Provider {
	return func() *schema.Provider {
		p := &schema.Provider{
			Schema: map[string]*schema.Schema{
				"url": {
					Type:        schema.TypeString,
					Description: fmt.Sprintf("This is the URL of Redis Cloud and will default to `https://api.redislabs.com/v1`. This can also be set by the `%s` environment variable.", rediscloudApi.RedisCloudUrlEnvVar),
					Optional:    true,
					DefaultFunc: schema.EnvDefaultFunc(rediscloudApi.RedisCloudUrlEnvVar, ""),
				},
				"api_key": {
					Type:        schema.TypeString,
					Description: fmt.Sprintf("This is the Redis Cloud API key. Required together with the other Cloud credential when using Cloud API resources; optional when using only Iris bearer authentication. May also be set by the `%s` environment variable.", rediscloudApi.AccessKeyEnvVar),
					Optional:    true,
				},
				"secret_key": {
					Type:        schema.TypeString,
					Description: fmt.Sprintf("This is the Redis Cloud API secret key. Required together with the other Cloud credential when using Cloud API resources; optional when using only Iris bearer authentication. May also be set by the `%s` environment variable.", rediscloudApi.SecretKeyEnvVar),
					Optional:    true,
				},
			},
			DataSourcesMap: map[string]*schema.Resource{
				// Note the difference in public data-source name and the file/method name.
				// This is to help the developer relate their changes to what they would see happening in the Redis Console.
				// <default> == flexible == pro
				// Note: rediscloud_subscription is served by the Plugin Framework provider
				// Note: rediscloud_database is served by the Plugin Framework provider
				"rediscloud_database_modules": dataSourceRedisCloudDatabaseModules(),
				// Note: rediscloud_regions is served by the Plugin Framework provider
				// Note: regiscloud_essentials_plan is served by the Plugin Framework provider
				// Note: rediscloud_essentials_subscription is served by the Plugin Framework provider
				"rediscloud_essentials_database":               dataSourceRedisCloudEssentialsDatabase(),
				"rediscloud_subscription_peerings":             dataSourceRedisCloudSubscriptionPeerings(),
				"rediscloud_private_service_connect":           dataSourcePrivateServiceConnect(),
				"rediscloud_private_service_connect_endpoints": dataSourcePrivateServiceConnectEndpoints(),
				// Note: rediscloud_active_active_subscription is served by the Plugin Framework provider
				"rediscloud_active_active_subscription_regions":         dataSourceRedisCloudActiveActiveSubscriptionRegions(),
				"rediscloud_private_link":                               privatelink.DataSourcePrivateLink(),
				"rediscloud_private_link_endpoint_script":               privatelink.DataSourcePrivateLinkEndpointScript(),
				"rediscloud_active_active_private_link":                 privatelink.DataSourceActiveActivePrivateLink(),
				"rediscloud_active_active_private_link_endpoint_script": privatelink.DataSourceActiveActivePrivateLinkEndpointScript(),

				// Note the difference in public data-source name and the file/method name.
				// active_active_subscription_database == active_active_database
				"rediscloud_active_active_subscription_database":             dataSourceRedisCloudActiveActiveDatabase(),
				"rediscloud_active_active_private_service_connect":           dataSourceActiveActivePrivateServiceConnect(),
				"rediscloud_active_active_private_service_connect_endpoints": dataSourceActiveActivePrivateServiceConnectEndpoints(),
				"rediscloud_transit_gateway":                                 dataSourceTransitGateway(),
				"rediscloud_active_active_transit_gateway":                   dataSourceActiveActiveTransitGateway(),
				"rediscloud_transit_gateway_invitations":                     transitgateway.DataSourceRedisCloudTransitGatewayInvitations(),
				"rediscloud_active_active_transit_gateway_invitations":       transitgateway.DataSourceRedisCloudActiveActiveTransitGatewayInvitations(),
				// Note: rediscloud_acl_role is served by the Plugin Framework provider
			},
			ResourcesMap: map[string]*schema.Resource{
				// Note: rediscloud_cloud_account is served by the Plugin Framework provider
				"rediscloud_essentials_subscription": resourceRedisCloudEssentialsSubscription(),
				"rediscloud_essentials_database":     resourceRedisCloudEssentialsDatabase(),
				// Note the difference in public resource name and the file/method name.
				// <default> == flexible == pro
				"rediscloud_subscription":                              pro.ResourceRedisCloudProSubscription(),
				"rediscloud_subscription_database":                     pro.ResourceRedisCloudProDatabase(),
				"rediscloud_subscription_peering":                      resourceRedisCloudSubscriptionPeering(),
				"rediscloud_private_service_connect":                   resourceRedisCloudPrivateServiceConnect(),
				"rediscloud_private_service_connect_endpoint":          resourceRedisCloudPrivateServiceConnectEndpoint(),
				"rediscloud_private_service_connect_endpoint_accepter": resourceRedisCloudPrivateServiceConnectEndpointAccepter(),
				"rediscloud_private_link":                              privatelink.ResourceRedisCloudPrivateLink(),
				"rediscloud_active_active_private_link":                privatelink.ResourceRedisCloudActiveActivePrivateLink(),

				"rediscloud_active_active_subscription": resourceRedisCloudActiveActiveSubscription(),
				// Note: rediscloud_active_active_subscription_database is served by the Plugin Framework provider
				"rediscloud_active_active_subscription_regions":                      resourceRedisCloudActiveActiveSubscriptionRegions(),
				"rediscloud_active_active_subscription_peering":                      resourceRedisCloudActiveActiveSubscriptionPeering(),
				"rediscloud_active_active_private_service_connect":                   resourceRedisCloudActiveActivePrivateServiceConnect(),
				"rediscloud_active_active_private_service_connect_endpoint":          resourceRedisCloudActiveActivePrivateServiceConnectEndpoint(),
				"rediscloud_active_active_private_service_connect_endpoint_accepter": resourceRedisCloudActiveActivePrivateServiceConnectEndpointAccepter(),
				"rediscloud_transit_gateway_attachment":                              resourceRedisCloudTransitGatewayAttachment(),
				"rediscloud_active_active_transit_gateway_attachment":                resourceRedisCloudActiveActiveTransitGatewayAttachment(),
				"rediscloud_transit_gateway_route":                                   resourceRedisCloudTransitGatewayRoute(),
				"rediscloud_active_active_transit_gateway_route":                     resourceRedisCloudActiveActiveTransitGatewayRoute(),
				"rediscloud_transit_gateway_invitation_acceptor":                     transitgateway.ResourceRedisCloudTransitGatewayInvitationAcceptor(),
				"rediscloud_active_active_transit_gateway_invitation_acceptor":       transitgateway.ResourceRedisCloudActiveActiveTransitGatewayInvitationAcceptor(),
				"rediscloud_acl_rule":                                                resourceRedisCloudAclRule(),
				"rediscloud_acl_role":                                                resourceRedisCloudAclRole(),
				"rediscloud_acl_user":                                                resourceRedisCloudAclUser(),
			},
		}

		for _, setting := range irisSettings {
			p.Schema[setting.name] = &schema.Schema{Type: schema.TypeString, Optional: true, Sensitive: setting.sensitive, Description: setting.description + " May also be set using " + setting.env + "."}
		}

		p.ConfigureContextFunc = configure(version, p)

		return p
	}
}

func configure(version string, p *schema.Provider) func(context.Context, *schema.ResourceData) (interface{}, diag.Diagnostics) {
	return func(_ context.Context, d *schema.ResourceData) (interface{}, diag.Diagnostics) {
		// Resolved once, like the Framework half does, so the Cloud client and the
		// Iris services use the same credentials.
		apiKey := resolveCloudCredential(sdkConfigured(d, "api_key"), rediscloudApi.AccessKeyEnvVar)
		secretKey := resolveCloudCredential(sdkConfigured(d, "secret_key"), rediscloudApi.SecretKeyEnvVar)
		irisValues := map[string]string{"api_key": apiKey, "secret_key": secretKey}
		for _, setting := range irisSettings {
			irisValues[setting.name] = d.Get(setting.name).(string)
		}
		// Framework reports unknown settings explicitly. SDK string access would
		// otherwise turn them into misleading missing-credential diagnostics.
		if d.GetRawConfig().IsWhollyKnown() {
			if _, err := irisServiceConfigs(irisValues); err != nil {
				return nil, diag.FromErr(err)
			}
		}

		var config []rediscloudApi.Option
		config = append(config, rediscloudApi.AdditionalUserAgent(p.UserAgent("terraform-provider-rediscloud", version)))

		url := d.Get("url").(string)

		if url != "" {
			config = append(config, rediscloudApi.BaseURL(url))
		}

		config = append(config, rediscloudApi.Auth(apiKey, secretKey))
		// Iris-only configurations omit the Cloud credentials, so a Cloud call without them
		// is refused when it is made and not when the provider is configured.
		config = append(config, rediscloudApi.Transporter(client.RequireCloudCredentials(http.DefaultTransport)))

		if logging.IsDebugOrHigher() {
			config = append(config, rediscloudApi.LogRequests(true))
		}

		config = append(config, rediscloudApi.Logger(&debugLogger{}))

		apiClient, err := rediscloudApi.NewClient(config...)
		if err != nil {
			return nil, diag.FromErr(err)
		}

		return &client.ApiClient{
			Client: apiClient,
		}, nil
	}
}

type debugLogger struct{}

func (d *debugLogger) Printf(format string, v ...interface{}) {
	log.Printf("[DEBUG] [rediscloud-go-api] "+format, v...)
}

func (d *debugLogger) Println(v ...interface{}) {
	var items []string
	for _, i := range v {
		items = append(items, fmt.Sprintf("%s", i))
	}
	log.Printf("[DEBUG] [rediscloud-go-api] %s", strings.Join(items, " "))
}
