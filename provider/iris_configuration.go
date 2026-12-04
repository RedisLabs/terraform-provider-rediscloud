package provider

import (
	"fmt"
	"os"

	rediscloudApi "github.com/RedisLabs/rediscloud-go-api"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
)

type irisSetting struct {
	name, env, description string
	sensitive              bool
}

var irisSettings = []irisSetting{
	{"iris_url", "REDISCLOUD_IRIS_URL", "Shared Iris gateway origin or proxy prefix, without service paths. Used for both Agent Memory and Identity Service.", false},
	{"iris_agent_memory_token", "REDISCLOUD_IRIS_AGENT_MEMORY_TOKEN", "Bearer token for the direct Iris Agent Memory control plane.", true},
	{"iris_identity_token", "REDISCLOUD_IRIS_IDENTITY_TOKEN", "Bearer token for the direct Iris Identity Service control plane.", true},
}

// Both halves of the mux use identical settings and environment fallbacks.
func irisServiceConfigs(values map[string]string) (map[string]client.IrisServiceConfig, error) {
	for _, setting := range irisSettings {
		if values[setting.name] == "" {
			values[setting.name] = os.Getenv(setting.env)
		}
	}
	for _, key := range []struct{ name, env string }{{"api_key", rediscloudApi.AccessKeyEnvVar}, {"secret_key", rediscloudApi.SecretKeyEnvVar}} {
		if values[key.name] == "" {
			values[key.name] = os.Getenv(key.env)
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

func irisClients(values map[string]string, version string) (map[string]*client.IrisServiceClient, error) {
	configs, err := irisServiceConfigs(values)
	if err != nil {
		return nil, err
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
