package iris

import (
	"context"
	"net/http"
	"net/url"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
)

// The Agent Memory control plane's memory-type endpoints. Types live in a store's
// registry, so every call is addressed by store and type name and escaped here.

func agentMemoryTypesPath(storeID types.String) string {
	return agentMemoryStorePath(storeID) + "/memory-types"
}

func agentMemoryTypePath(storeID, name types.String) string {
	return agentMemoryTypesPath(storeID) + "/" + escaped(name)
}

func createAgentMemoryType(ctx context.Context, c *client.IrisServiceClient, storeID types.String, body agentMemoryTypeCreateRequest) (*agentMemoryTypeResponse, error) {
	var created agentMemoryTypeResponse
	if err := c.Do(ctx, http.MethodPost, agentMemoryTypesPath(storeID), nil, body, &created); err != nil {
		return nil, err
	}
	return &created, nil
}

// getAgentMemoryType also checks that the service answered for the type that was
// asked for.
func getAgentMemoryType(ctx context.Context, c *client.IrisServiceClient, storeID, name types.String) (*agentMemoryTypeResponse, error) {
	var current agentMemoryTypeResponse
	if err := c.Do(ctx, http.MethodGet, agentMemoryTypePath(storeID, name), nil, nil, &current); err != nil {
		return nil, err
	}
	if err := verifyID(name, current.Name); err != nil {
		return nil, err
	}
	return &current, nil
}

// updateAgentMemoryType sends the body, which carries the revision the change is
// based on. It decodes the response into result only when result is not nil.
func updateAgentMemoryType(ctx context.Context, c *client.IrisServiceClient, storeID, name types.String, body agentMemoryTypeUpdateRequest, result *agentMemoryTypeResponse) error {
	if result == nil {
		return c.Do(ctx, http.MethodPatch, agentMemoryTypePath(storeID, name), nil, body, nil)
	}
	return c.Do(ctx, http.MethodPatch, agentMemoryTypePath(storeID, name), nil, body, result)
}

// deleteAgentMemoryType takes the revision as a parameter so that a delete is
// always conditional on the revision the caller last read.
func deleteAgentMemoryType(ctx context.Context, c *client.IrisServiceClient, storeID, name types.String, expectedRevision string) error {
	query := url.Values{"expectedRevision": {expectedRevision}}
	return c.Do(ctx, http.MethodDelete, agentMemoryTypePath(storeID, name), query, nil, nil)
}
