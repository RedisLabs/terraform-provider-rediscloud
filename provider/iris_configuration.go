package provider

import (
	"fmt"
	"os"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
)

type irisSetting struct {
	name, env, description string
	sensitive              bool
}

var irisSettings = []irisSetting{
	{"iris_url", "REDISULTRA_IRIS_URL", "Full URL of the Iris gateway, region path included (for example `https://app.example.com/api/ultra/aws-use1-0`), without service paths. Used as written for both Agent Memory and Identity Service, so the provider does not look the gateway up. Required with an Iris bearer token. When it is not set, the provider finds the gateway through `ultra_url`.", false},
	{"ultra_url", "REDISULTRA_URL", "Origin of the Redis Cloud global API, which the provider asks for the home endpoint of the account (`/api/ultra/global/v1alpha1/accounts/me`) to find the Iris gateway when `iris_url` is not set. Defaults to `" + defaultUltraURL + "`. Ignored when `iris_url` is set.", false},
	{"iris_agent_memory_token", "REDISCLOUD_IRIS_AGENT_MEMORY_TOKEN", "Bearer token for the direct Iris Agent Memory control plane.", true},
	{"iris_identity_token", "REDISCLOUD_IRIS_IDENTITY_TOKEN", "Bearer token for the direct Iris Identity Service control plane.", true},
}

// Both halves of the mux use identical settings and environment fallbacks. The
// caller passes the Cloud key and secret already resolved (see
// resolveCloudCredential), so that an empty value is not replaced by the
// environment here after the Cloud client has been given the empty one.
func irisServiceConfigs(values map[string]string) (map[string]client.IrisServiceConfig, error) {
	for _, setting := range irisSettings {
		if values[setting.name] == "" {
			values[setting.name] = os.Getenv(setting.env)
		}
	}
	services := map[string]client.IrisServiceConfig{}
	hasBearer := values["iris_agent_memory_token"] != "" || values["iris_identity_token"] != ""
	for _, service := range []struct{ name, prefix string }{{"agent-memory", "iris_agent_memory"}, {"identity", "iris_identity"}} {
		endpoint, token := values["iris_url"], values[service.prefix+"_token"]
		if endpoint == "" && token == "" {
			continue
		}
		if (values["api_key"] == "") != (values["secret_key"] == "") {
			return nil, fmt.Errorf("api_key and secret_key must be provided together, including when using Iris; set the missing credential or omit both for Iris-only bearer authentication")
		}
		if endpoint == "" {
			return nil, fmt.Errorf("iris_url is required when an Iris token is set")
		}
		// A bearer-only configuration may manage just one service. Cloud gateway
		// credentials authenticate both services when no bearer overrides them.
		if token == "" && values["api_key"] == "" && hasBearer {
			continue
		}
		if service.name == "identity" {
			endpoint = client.IrisIdentityURL(endpoint)
		}
		serviceConfig := client.IrisServiceConfig{URL: endpoint, Token: token, APIKey: values["api_key"], SecretKey: values["secret_key"]}
		err := client.ValidateIrisServiceConfig(serviceConfig)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", service.prefix, err)
		}
		services[service.name] = serviceConfig
	}
	return services, nil
}

// defaultUltraURL serves the global API, which is not served beside the Redis Cloud API on every
// deployment, so discovery does not use the Cloud URL.
const defaultUltraURL = "https://cloud.redis.io"

// discoveryURL is the host that is asked for the account's home endpoint: ultra_url, or the default.
func discoveryURL(values map[string]string) string {
	if values["ultra_url"] != "" {
		return values["ultra_url"]
	}
	return defaultUltraURL
}

// discoveredIrisConfigs configures both services to find their gateway through the global API,
// for a configuration that sets neither iris_url, which is the way to name a gateway directly, nor
// an Iris token. Only the Cloud key and secret then authenticate, so without both the services
// stay unconfigured. The home endpoint of the account is asked for on the first Iris request, so a
// configuration that uses no Iris resource never makes the lookup. Both services share one
// gateway and so one lookup.
func discoveredIrisConfigs(values map[string]string, version string) (map[string]client.IrisServiceConfig, error) {
	if values["iris_url"] != "" || values["iris_agent_memory_token"] != "" || values["iris_identity_token"] != "" ||
		values["api_key"] == "" || values["secret_key"] == "" {
		return nil, nil
	}
	credentials := client.IrisServiceConfig{APIKey: values["api_key"], SecretKey: values["secret_key"], Version: version}
	lookup := credentials
	lookup.URL = discoveryURL(values)
	// The lookup is made later, so a URL that cannot be used is reported now and not at the first request.
	if err := client.ValidateIrisServiceConfig(lookup); err != nil {
		return nil, fmt.Errorf("ultra_url: %w", err)
	}
	gateway := client.NewIrisGateway(lookup)
	agentMemory, identity := credentials, credentials
	agentMemory.Gateway = gateway
	identity.Gateway, identity.Path = gateway, client.IrisIdentityPath
	return map[string]client.IrisServiceConfig{"agent-memory": agentMemory, "identity": identity}, nil
}

func irisClients(values map[string]string, version string) (map[string]*client.IrisServiceClient, error) {
	configs, err := irisServiceConfigs(values)
	if err != nil {
		return nil, err
	}
	if len(configs) == 0 {
		if configs, err = discoveredIrisConfigs(values, version); err != nil {
			return nil, err
		}
	}
	services := make(map[string]*client.IrisServiceClient, len(configs))
	for name, config := range configs {
		config.Version = version
		connector, err := client.NewIrisServiceClient(config)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		services[name] = connector
	}
	return services, nil
}
