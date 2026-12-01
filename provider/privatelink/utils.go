package privatelink

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sort"
	"strconv"
	"time"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	pl "github.com/RedisLabs/rediscloud-go-api/service/privatelink"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
)

func waitForPrivateLinkToBeActive(ctx context.Context, client *client.ApiClient, subscriptionId int, timeout time.Duration) error {
	wait := &retry.StateChangeConf{
		Pending: []string{
			pl.PrivateLinkStatusInitializing},
		Target:       []string{pl.PrivateLinkStatusActive},
		Timeout:      timeout,
		Delay:        client.WaitDelay(10 * time.Second),
		PollInterval: client.WaitPollInterval(10 * time.Second),
		Refresh: func() (result interface{}, state string, err error) {
			log.Printf("[DEBUG] Waiting for private link %d to be active", subscriptionId)

			privateLink, err := client.Client.PrivateLink.GetPrivateLink(ctx, subscriptionId)
			if err != nil {
				// NotFound during wait means the privatelink is still being provisioned
				// (API returns empty response while initialising). Treat as retryable.
				var notFound *pl.NotFound
				if errors.As(err, &notFound) {
					return nil, pl.PrivateLinkStatusInitializing, nil
				}
				return nil, "", err
			}

			// Preserve the response so a failed wait can include the API's error detail.
			return privateLink, *privateLink.Status, nil
		}}
	if result, err := wait.WaitForStateContext(ctx); err != nil {
		if privateLink, ok := result.(*pl.PrivateLink); ok && redis.StringValue(privateLink.ErrorMessage) != "" {
			return fmt.Errorf("%w; API error: %s", err, *privateLink.ErrorMessage)
		}
		return err
	}

	return nil
}

func waitForActiveActivePrivateLinkToBeActive(ctx context.Context, client *client.ApiClient, subscriptionId int, regionId int, timeout time.Duration) error {
	wait := &retry.StateChangeConf{
		Pending: []string{
			pl.PrivateLinkStatusInitializing},
		Target:       []string{pl.PrivateLinkStatusActive},
		Timeout:      timeout,
		Delay:        client.WaitDelay(10 * time.Second),
		PollInterval: client.WaitPollInterval(10 * time.Second),
		Refresh: func() (result interface{}, state string, err error) {
			log.Printf("[DEBUG] Waiting for private link %d to be active", subscriptionId)

			privateLink, err := client.Client.PrivateLink.GetActiveActivePrivateLink(ctx, subscriptionId, regionId)
			if err != nil {
				// NotFound during wait means the privatelink is still being provisioned
				// (API returns empty response while initialising). Treat as retryable.
				var notFound *pl.NotFoundActiveActive
				if errors.As(err, &notFound) {
					return nil, pl.PrivateLinkStatusInitializing, nil
				}
				return nil, "", err
			}

			// Preserve the response so a failed wait can include the API's error detail.
			return privateLink, *privateLink.Status, nil
		}}
	if result, err := wait.WaitForStateContext(ctx); err != nil {
		if privateLink, ok := result.(*pl.PrivateLink); ok && redis.StringValue(privateLink.ErrorMessage) != "" {
			return fmt.Errorf("%w; API error: %s", err, *privateLink.ErrorMessage)
		}
		return err
	}

	return nil
}

func principalsFromSet(principals *schema.Set) []pl.PrivateLinkPrincipal {
	var createPrincipals []pl.PrivateLinkPrincipal
	for _, principal := range principals.List() {
		principalMap := principal.(map[string]interface{})

		createPrincipal := pl.PrivateLinkPrincipal{
			Principal: redis.String(principalMap["principal"].(string)),
			Alias:     redis.String(principalMap["principal_alias"].(string)),
			Type:      redis.String(principalMap["principal_type"].(string)),
		}

		createPrincipals = append(createPrincipals, createPrincipal)
	}

	sort.Slice(createPrincipals, func(i, j int) bool {
		return *createPrincipals[i].Principal < *createPrincipals[j].Principal
	})

	return createPrincipals
}

// FlattenPrincipals converts private link principals to Terraform state shape.
func FlattenPrincipals(principals []*pl.PrivateLinkPrincipal) []map[string]interface{} {
	var tfs = make([]map[string]interface{}, 0)

	for _, principal := range principals {
		tf := map[string]interface{}{
			"principal":       redis.StringValue(principal.Principal),
			"principal_type":  redis.StringValue(principal.Type),
			"principal_alias": redis.StringValue(principal.Alias),
		}
		tfs = append(tfs, tf)
	}

	sort.Slice(tfs, func(i, j int) bool {
		return tfs[i]["principal"].(string) < tfs[j]["principal"].(string)
	})

	return tfs
}

// FlattenDatabases converts private link databases to Terraform state shape.
func FlattenDatabases(databases []*pl.PrivateLinkDatabase) []map[string]interface{} {
	var tfs = make([]map[string]interface{}, 0)

	for _, db := range databases {
		tf := map[string]interface{}{
			"database_id":            redis.IntValue(db.DatabaseId),
			"port":                   redis.IntValue(db.Port),
			"resource_link_endpoint": redis.StringValue(db.ResourceLinkEndpoint),
		}
		tfs = append(tfs, tf)
	}
	return tfs
}

// FlattenConnections converts private link connections to Terraform state shape.
func FlattenConnections(connections []*pl.PrivateLinkConnection) []map[string]interface{} {
	var tfs = make([]map[string]interface{}, 0)

	for _, connection := range connections {
		tf := map[string]interface{}{
			"association_id":   redis.StringValue(connection.AssociationId),
			"connection_id":    redis.StringValue(connection.ConnectionId),
			"connection_type":  redis.StringValue(connection.Type),
			"owner_id":         redis.StringValue(connection.OwnerId),
			"association_date": redis.StringValue(connection.AssociationDate),
		}
		tfs = append(tfs, tf)
	}

	return tfs
}

func makeActiveActivePrivateLinkId(subId int, regionId int) string {
	return strconv.Itoa(subId) + "/" + strconv.Itoa(regionId)
}
