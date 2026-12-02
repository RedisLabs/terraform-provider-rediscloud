package iris

import (
	"context"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
)

// The Identity Service's API-key endpoints. The resource calls these instead of
// assembling paths, so a key identifier is always escaped the same way.

const identityAPIKeysPath = "/v1/api-keys"

func identityAPIKeyPath(id types.String) string { return identityAPIKeysPath + "/" + escaped(id) }

// createIdentityAPIKey returns the only response that carries the token.
func createIdentityAPIKey(ctx context.Context, c *client.IrisServiceClient, body identityAPIKeyCreateRequest) (*identityAPIKeyResponse, error) {
	var created identityAPIKeyResponse
	if err := c.Do(ctx, http.MethodPost, identityAPIKeysPath, nil, body, &created); err != nil {
		return nil, err
	}
	return &created, nil
}

// getIdentityAPIKey also checks that the service answered for the key that was
// asked for.
func getIdentityAPIKey(ctx context.Context, c *client.IrisServiceClient, id types.String) (*identityAPIKeyResponse, error) {
	var current identityAPIKeyResponse
	if err := c.Do(ctx, http.MethodGet, identityAPIKeyPath(id), nil, nil, &current); err != nil {
		return nil, err
	}
	if err := verifyID(id, current.KeyID); err != nil {
		return nil, err
	}
	return &current, nil
}

func updateIdentityAPIKey(ctx context.Context, c *client.IrisServiceClient, id types.String, body identityAPIKeyUpdateRequest) error {
	return c.Do(ctx, http.MethodPatch, identityAPIKeyPath(id), nil, body, nil)
}

func deleteIdentityAPIKey(ctx context.Context, c *client.IrisServiceClient, id types.String) error {
	return c.Do(ctx, http.MethodDelete, identityAPIKeyPath(id), nil, nil, nil)
}
