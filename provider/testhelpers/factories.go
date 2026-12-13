package testhelpers

import (
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider"
)

// ProtoV6ProviderFactories returns a fresh provider factories map for use in
// acceptance tests. A new map is returned each call to prevent cross-test mutation.
func ProtoV6ProviderFactories() map[string]func() (tfprotov6.ProviderServer, error) {
	return map[string]func() (tfprotov6.ProviderServer, error){
		"rediscloud": func() (tfprotov6.ProviderServer, error) {
			muxServer, err := provider.MuxProviderServerCreator(
				provider.NewSdkProvider("99.99.99")(),
				provider.NewFrameworkProvider("99.99.99")(),
			)
			if err != nil {
				return nil, err
			}
			return muxServer(), nil
		},
	}
}
