package testhelpers

import (
	"os"
	"time"

	"github.com/hashicorp/terraform-plugin-go/tfprotov5"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider"
)

// ProtoV5ProviderFactories returns a fresh provider factories map for use in
// acceptance tests. A new map is returned each call to prevent cross-test mutation.
func ProtoV5ProviderFactories() map[string]func() (tfprotov5.ProviderServer, error) {
	return map[string]func() (tfprotov5.ProviderServer, error){
		"rediscloud": func() (tfprotov5.ProviderServer, error) {
			sdkProvider := provider.NewSdkProvider("99.99.99")()
			if os.Getenv("TF_ACC") == "1" {
				// Staging queues can delay several commands within one subscription create.
				createTimeout := 45 * time.Minute
				sdkProvider.ResourcesMap["rediscloud_subscription"].Timeouts.Create = &createTimeout
				sdkProvider.ResourcesMap["rediscloud_active_active_subscription"].Timeouts.Create = &createTimeout
			}
			muxServer, err := provider.MuxProviderServerCreator(
				sdkProvider,
				provider.NewFrameworkProvider("99.99.99")(),
			)
			if err != nil {
				return nil, err
			}
			return muxServer(), nil
		},
	}
}
