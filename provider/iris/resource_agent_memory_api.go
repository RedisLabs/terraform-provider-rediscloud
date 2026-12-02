package iris

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
)

// The Agent Memory control plane's store endpoints. The resource calls these
// instead of assembling paths and queries, so an identifier is always escaped the
// same way and a call cannot go out with the wrong method or without its query.

const agentMemoryStoresPath = "/iris/v1/agent-memory/stores"

func agentMemoryStorePath(id types.String) string { return agentMemoryStoresPath + "/" + escaped(id) }

func createAgentMemoryStore(ctx context.Context, c *client.IrisServiceClient, body agentMemoryCreateRequest) (*agentMemoryResponse, error) {
	var created agentMemoryResponse
	if err := c.Do(ctx, http.MethodPost, agentMemoryStoresPath, nil, body, &created); err != nil {
		return nil, err
	}
	return &created, nil
}

// getAgentMemoryStore also checks that the service answered for the store that was
// asked for, so no caller can adopt another store's settings.
func getAgentMemoryStore(ctx context.Context, c *client.IrisServiceClient, id types.String) (*agentMemoryResponse, error) {
	var current agentMemoryResponse
	if err := c.Do(ctx, http.MethodGet, agentMemoryStorePath(id), nil, nil, &current); err != nil {
		return nil, err
	}
	if err := verifyID(id, current.StoreID); err != nil {
		return nil, err
	}
	return &current, nil
}

func updateAgentMemoryStore(ctx context.Context, c *client.IrisServiceClient, id types.String, body agentMemorySettings) error {
	return c.Do(ctx, http.MethodPatch, agentMemoryStorePath(id), nil, body, nil)
}

// deleteAgentMemoryStore always states whether to flush short-term sessions, so the
// resource's setting is never left to a service default.
func deleteAgentMemoryStore(ctx context.Context, c *client.IrisServiceClient, id types.String, flush bool) error {
	query := url.Values{"flush": {fmt.Sprint(flush)}}
	return c.Do(ctx, http.MethodDelete, agentMemoryStorePath(id), query, nil, nil)
}
