package utils

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"sync/atomic"
	"time"

	"github.com/RedisLabs/rediscloud-go-api/service/databases"
	pl "github.com/RedisLabs/rediscloud-go-api/service/privatelink"
	"github.com/RedisLabs/rediscloud-go-api/service/transit_gateway/attachments"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/RedisLabs/rediscloud-go-api/service/subscriptions"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
)

func WaitForSubscriptionToBeDeleted(ctx context.Context, id int, api *client.ApiClient, timeout time.Duration) error {
	_, err := WaitForSubscriptionToBeStatus(ctx, id, api, timeout, []string{subscriptions.SubscriptionStatusDeleted}, subscriptions.SubscriptionStatusDeleting)
	return err
}

func WaitForSubscriptionToBeActive(ctx context.Context, id int, api *client.ApiClient, timeout time.Duration) error {
	_, err := WaitForSubscriptionToBeStatus(ctx, id, api, timeout, []string{subscriptions.SubscriptionStatusActive})
	return err
}

func WaitForSubscriptionToBeStatus(ctx context.Context, id int, api *client.ApiClient, timeout time.Duration, targetStatuses []string, pendingStatuses ...string) (string, error) {
	if len(pendingStatuses) == 0 {
		pendingStatuses = []string{subscriptions.SubscriptionStatusPending}
	}

	var lastStatus atomic.Pointer[string]
	wait := &retry.StateChangeConf{
		Pending:      pendingStatuses,
		Target:       targetStatuses,
		Timeout:      timeout,
		Delay:        api.WaitDelay(10 * time.Second),
		PollInterval: api.WaitPollInterval(30 * time.Second),

		Refresh: func() (result interface{}, state string, err error) {
			log.Printf("[DEBUG] Waiting for subscription %d to reach one of %v", id, targetStatuses)

			subscription, err := api.Client.Subscription.Get(ctx, id)
			if err != nil {
				// Once explicit or automatic deletion removes the subscription, polling returns
				// NotFound. Treat that as success only when deleted is an accepted target;
				// waiters for other statuses must still return the API error.
				var notFound *subscriptions.NotFound
				if slices.Contains(targetStatuses, subscriptions.SubscriptionStatusDeleted) && errors.As(err, &notFound) {
					return subscriptions.SubscriptionStatusDeleted, subscriptions.SubscriptionStatusDeleted, nil
				}
				return nil, "", err
			}

			if redis.StringValue(subscription.Status) != "" {
				lastStatus.Store(subscription.Status)
			}
			return redis.StringValue(subscription.Status), redis.StringValue(subscription.Status), nil
		},
	}
	result, err := wait.WaitForStateContext(ctx)
	if err != nil {
		if status := lastStatus.Load(); status != nil {
			return "", fmt.Errorf("subscription %d last observed status %s: %w", id, *status, err)
		}
		return "", err
	}

	return result.(string), nil
}

// WaitForSubscriptionPublicEndpointAccess waits for the subscription's public_endpoint_access
// property to match the expected value. This handles API eventual consistency after updates.
func WaitForSubscriptionPublicEndpointAccess(ctx context.Context, id int, api *client.ApiClient, expected bool, timeout time.Duration) error {
	wait := &retry.StateChangeConf{
		Pending:      []string{"waiting"},
		Target:       []string{"matched"},
		Timeout:      timeout,
		Delay:        api.WaitDelay(2 * time.Second),
		PollInterval: api.WaitPollInterval(5 * time.Second),

		Refresh: func() (result interface{}, state string, err error) {
			log.Printf("[DEBUG] Waiting for subscription %d public_endpoint_access to be %t", id, expected)

			subscription, err := api.Client.Subscription.Get(ctx, id)
			if err != nil {
				return nil, "", err
			}

			// Default to true if nil (API behaviour)
			actual := subscription.PublicEndpointAccess == nil || *subscription.PublicEndpointAccess
			if actual == expected {
				return subscription, "matched", nil
			}
			return subscription, "waiting", nil
		},
	}
	if _, err := wait.WaitForStateContext(ctx); err != nil {
		return err
	}

	return nil
}

func WaitForDatabaseToBeActive(ctx context.Context, subId, id int, api *client.ApiClient, timeout time.Duration, retryMissing bool) (*databases.Database, error) {
	const missing = "not found"
	var lastStatus atomic.Pointer[string]
	var lastMissing atomic.Pointer[databases.NotFound]
	wait := &retry.StateChangeConf{
		Pending: []string{
			missing,
			databases.StatusDraft,
			databases.StatusPending,
			databases.StatusActiveChangePending,
			databases.StatusRCPActiveChangeDraft,
			databases.StatusActiveChangeDraft,
			databases.StatusRCPDraft,
			databases.StatusRCPChangePending,
			databases.StatusProxyPolicyChangePending,
			databases.StatusProxyPolicyChangeDraft,
			databases.StatusDynamicEndpointsCreationPending,
			databases.StatusActiveUpgradePending,
			"bdb-update-pending", // Database update in progress.
			// TODO replace with api model string in next release
		},
		Target:       []string{databases.StatusActive},
		Timeout:      timeout,
		Delay:        api.WaitDelay(10 * time.Second),
		PollInterval: api.WaitPollInterval(30 * time.Second),

		Refresh: func() (result interface{}, state string, err error) {
			log.Printf("[DEBUG] Waiting for database %d to be active", id)

			database, err := api.Client.Database.Get(ctx, subId, id)
			if err != nil {
				var notFound *databases.NotFound
				if retryMissing && errors.As(err, &notFound) {
					lastMissing.Store(notFound)
					return missing, missing, nil
				}
				return nil, "", err
			}

			lastMissing.Store(nil)
			if redis.StringValue(database.Status) != "" {
				lastStatus.Store(database.Status)
			}
			return database, redis.StringValue(database.Status), nil
		},
	}
	if retryMissing {
		// Refresh can return an already active database on its first read.
		wait.Delay = 0
	}
	result, err := wait.WaitForStateContext(ctx)
	if err != nil {
		var timeoutErr *retry.TimeoutError
		if absent := lastMissing.Load(); absent != nil && (errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.As(err, &timeoutErr)) {
			err = fmt.Errorf("database %d/%d was not found: %w (%w)", subId, id, err, absent)
		}
		if status := lastStatus.Load(); status != nil {
			err = fmt.Errorf("database %d/%d last observed status %s: %w", subId, id, *status, err)
		}
		return nil, err
	}
	return result.(*databases.Database), nil
}

const (
	// TransitGatewayAttachmentWaitStateWaiting is the synthetic pending state used when no attachment provides a
	// more specific API state.
	TransitGatewayAttachmentWaitStateWaiting = "waiting"
	// TransitGatewayAttachmentWaitStateFound is the synthetic target state used when matching does not depend on
	// attachment lifecycle state.
	TransitGatewayAttachmentWaitStateFound = "found"
	// TransitGatewayAttachmentStatusAvailable is the API lifecycle state used when availability is the target
	// condition.
	TransitGatewayAttachmentStatusAvailable = "available"
)

// TransitGatewayAttachmentPendingStates contains API lifecycle states that keep an availability wait active.
var TransitGatewayAttachmentPendingStates = []string{
	"provisioning",
	"initiating-request",
	"pending",
	"pendingAcceptance",
	"modifying",
	"deleting",
	"rejecting",
	"failing",
	"rollingBack",
}

// TransitGatewayAttachmentTerminalStates contains API lifecycle states that stop an availability wait with an error.
var TransitGatewayAttachmentTerminalStates = []string{
	"failed",
	"rejected",
	"deleted",
}

// TransitGatewayAttachmentMatcher evaluates one attachment for a wait condition. Return an empty state when the
// attachment is irrelevant, a pending state when the attachment should keep the wait active, and a target state when
// the attachment matches. Return an error when observing the attachment means the wait cannot succeed.
type TransitGatewayAttachmentMatcher func(
	tgw *attachments.TransitGatewayAttachment,
) (matched bool, state string, err error)

// WaitForTransitGatewayAttachmentsToMatch waits until the selected Transit Gateway API response contains one or more
// attachments accepted by matcher. The region ID is only used for Active-Active subscriptions.
func WaitForTransitGatewayAttachmentsToMatch(
	ctx context.Context,
	subId int,
	api *client.ApiClient,
	matcher TransitGatewayAttachmentMatcher,
	timeout time.Duration,
	subscriptionType string,
	regionId int,
) ([]*attachments.TransitGatewayAttachment, error) {
	gatewayName := "Transit Gateway"
	location := fmt.Sprintf("subscription %d", subId)
	if subscriptionType == subscriptions.SubscriptionDeploymentTypeActiveActive {
		gatewayName = "Active-Active Transit Gateway"
		location = fmt.Sprintf("subscription %d, region %d", subId, regionId)
	}

	waitingStates := append([]string{TransitGatewayAttachmentWaitStateWaiting}, TransitGatewayAttachmentPendingStates...)
	targetStates := []string{TransitGatewayAttachmentWaitStateFound, TransitGatewayAttachmentStatusAvailable}

	wait := &retry.StateChangeConf{
		Pending:      waitingStates,
		Target:       targetStates,
		Timeout:      timeout,
		Delay:        api.WaitDelay(5 * time.Second),
		PollInterval: api.WaitPollInterval(10 * time.Second),

		Refresh: func() (result interface{}, state string, err error) {
			log.Printf("[DEBUG] Waiting for matching %s attachments for %s", gatewayName, location)

			var tgwTask *attachments.GetAttachmentsTask
			var requestErr error
			// Call the correct API endpoint, based on the TGW type
			if subscriptionType == subscriptions.SubscriptionDeploymentTypeActiveActive {
				// Active-Active subscriptions use the regional API endpoint.
				tgwTask, requestErr = api.Client.TransitGatewayAttachments.GetActiveActive(ctx, subId, regionId)
			} else {
				// Single-region subscriptions use the subscription endpoint.
				tgwTask, requestErr = api.Client.TransitGatewayAttachments.Get(ctx, subId)
			}
			if requestErr != nil {
				return nil, "", requestErr
			}

			if tgwTask == nil || tgwTask.Response == nil || tgwTask.Response.Resource == nil {
				return struct{}{}, TransitGatewayAttachmentWaitStateWaiting, nil
			}

			att := tgwTask.Response.Resource.TransitGatewayAttachment
			matchingTgws, state, matchErr := matchTransitGatewayAttachments(att, matcher)
			if matchErr != nil {
				return nil, state, matchErr
			}
			if len(matchingTgws) == 0 {
				return struct{}{}, state, nil
			}

			return matchingTgws, state, nil
		},
	}

	result, err := wait.WaitForStateContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("waiting for %s attachments for %s: %w", gatewayName, location, err)
	}

	matchingTgws, ok := result.([]*attachments.TransitGatewayAttachment)
	if !ok {
		return nil, fmt.Errorf("internal error: unexpected result type from wait operation for %s", location)
	}

	return matchingTgws, nil
}

func matchTransitGatewayAttachments(
	tgws []*attachments.TransitGatewayAttachment,
	matcher TransitGatewayAttachmentMatcher,
) ([]*attachments.TransitGatewayAttachment, string, error) {
	var matchingTgws []*attachments.TransitGatewayAttachment
	// Keep polling when no attachment provides a more specific state.
	state := TransitGatewayAttachmentWaitStateWaiting
	for _, tgw := range tgws {
		matched, matcherState, err := matcher(tgw)
		if err != nil {
			return nil, matcherState, err
		}
		if matched {
			matchingTgws = append(matchingTgws, tgw)
		}
		// An empty state means this attachment is irrelevant. Preserve the state reported by a relevant attachment
		// so an unrelated attachment later in the API response cannot replace it.
		if matcherState != "" {
			state = matcherState
		}
	}

	return matchingTgws, state, nil
}

func WaitForSubscriptionToBeEncryptionKeyPending(ctx context.Context, id int, api *client.ApiClient, timeout time.Duration) error {
	wait := &retry.StateChangeConf{
		Pending:      []string{subscriptions.SubscriptionStatusPending},
		Target:       []string{subscriptions.SubscriptionStatusEncryptionKeyPending, subscriptions.SubscriptionStatusActive},
		Timeout:      timeout,
		Delay:        api.WaitDelay(10 * time.Second),
		PollInterval: api.WaitPollInterval(30 * time.Second),

		Refresh: func() (result interface{}, state string, err error) {
			log.Printf("[DEBUG] Waiting for subscription %d to be %s", id, subscriptions.SubscriptionStatusEncryptionKeyPending)

			subscription, err := api.Client.Subscription.Get(ctx, id)
			if err != nil {
				return nil, "", err
			}

			return redis.StringValue(subscription.Status), redis.StringValue(subscription.Status), nil
		},
	}
	if _, err := wait.WaitForStateContext(ctx); err != nil {
		return err
	}

	return nil
}

// Use WaitForPrivateLinkPrincipals to verify exact membership once all expected
// principals are associated or associating. Retry temporary mismatches to allow
// API reads to catch up with writes.
// The region ID is only used for Active-Active subscriptions.
// Pass a context bounded by the calling operation's timeout.
func WaitForPrivateLinkPrincipals(
	ctx context.Context,
	subId int,
	api *client.ApiClient,
	expected []pl.PrivateLinkPrincipal,
	timeout time.Duration,
	subscriptionType string,
	regionId int,
) error {
	// Refresh and timeout handling can run concurrently, so share the last
	// observation atomically for error reporting.
	var lastObservation atomic.Value
	lastObservation.Store("no principal list returned")
	wait := &retry.StateChangeConf{
		Pending:      []string{"pending"},
		Target:       []string{"matched"},
		Timeout:      timeout,
		PollInterval: 10 * time.Second,
		Refresh: func() (interface{}, string, error) {
			var link *pl.PrivateLink
			var err error
			if subscriptionType == subscriptions.SubscriptionDeploymentTypeActiveActive {
				link, err = api.Client.PrivateLink.GetActiveActivePrivateLink(ctx, subId, regionId)
			} else {
				link, err = api.Client.PrivateLink.GetPrivateLink(ctx, subId)
			}
			if err != nil {
				return nil, "", err
			}
			matched, err := privateLinkPrincipalsMatch(link.Principals, expected)
			if err != nil {
				return nil, "", err
			}
			if matched {
				return link, "matched", nil
			}
			lastObservation.Store(formatPrincipalLists(expected, link.Principals))
			return link, "pending", nil
		},
	}
	if _, err := wait.WaitForStateContext(ctx); err != nil {
		return fmt.Errorf("verifying PrivateLink principals: %w (last observed: %s)", err, lastObservation.Load().(string))
	}
	return nil
}

// Use WaitForPrivateLinkToBeDeleted after a delete task completes to confirm API
// absence. The region ID is only used for Active-Active subscriptions. Pass a
// context bounded by the calling operation's timeout.
func WaitForPrivateLinkToBeDeleted(
	ctx context.Context,
	subId int,
	api *client.ApiClient,
	timeout time.Duration,
	subscriptionType string,
	regionId int,
) error {
	wait := &retry.StateChangeConf{
		Pending:      []string{"pending"},
		Target:       []string{"deleted"},
		Timeout:      timeout,
		PollInterval: api.WaitPollInterval(10 * time.Second),
		Refresh: func() (interface{}, string, error) {
			var link *pl.PrivateLink
			var err error
			if subscriptionType == subscriptions.SubscriptionDeploymentTypeActiveActive {
				link, err = api.Client.PrivateLink.GetActiveActivePrivateLink(ctx, subId, regionId)
			} else {
				link, err = api.Client.PrivateLink.GetPrivateLink(ctx, subId)
			}
			if err != nil {
				var notFound *pl.NotFound
				var notFoundActiveActive *pl.NotFoundActiveActive
				if errors.As(err, &notFound) || errors.As(err, &notFoundActiveActive) {
					return "deleted", "deleted", nil
				}
				return nil, "", err
			}
			return link, "pending", nil
		},
	}
	if _, err := wait.WaitForStateContext(ctx); err != nil {
		return fmt.Errorf("verifying PrivateLink deletion: %w", err)
	}
	return nil
}

// Aliases label principals without changing access, so match membership by
// principal value and type while checking association status.
func privateLinkPrincipalsMatch(actual []*pl.PrivateLinkPrincipal, expected []pl.PrivateLinkPrincipal) (bool, error) {
	allMatched := true
	for _, principal := range expected {
		found := false
		for _, candidate := range actual {
			if candidate == nil || redis.StringValue(candidate.Principal) != redis.StringValue(principal.Principal) || redis.StringValue(candidate.Type) != redis.StringValue(principal.Type) {
				continue
			}
			status := redis.StringValue(candidate.Status)
			if status == pl.PrivateLinkPrincipalStatusFailed {
				return false, fmt.Errorf("PrivateLink principal %q association failed", redis.StringValue(principal.Principal))
			}
			// An associating principal can be waiting for the consumer to accept
			// its invitation. Acceptance happens separately from this operation.
			found = status == pl.PrivateLinkPrincipalStatusAssociated || status == pl.PrivateLinkPrincipalStatusAssociating
			break
		}
		if !found {
			// Missing or initialising principals can become ready on a later poll.
			// Record the mismatch, but keep checking the remaining requested
			// principals. An association already marked failed must be reported
			// immediately, even while other principals are not ready.
			allMatched = false
		}
	}
	// The resource owns the complete principal set, so an extra principal is
	// also a mismatch.
	return allMatched && len(actual) == len(expected), nil
}

func formatPrincipalLists(expected []pl.PrivateLinkPrincipal, actual []*pl.PrivateLinkPrincipal) string {
	expectedPrincipals := make([]string, len(expected))
	for i, principal := range expected {
		expectedPrincipals[i] = redis.StringValue(principal.Principal)
	}
	actualPrincipals := make([]string, len(actual))
	for i, principal := range actual {
		if principal != nil {
			actualPrincipals[i] = redis.StringValue(principal.Principal)
		}
	}
	return fmt.Sprintf("expected %v, got %v", expectedPrincipals, actualPrincipals)
}
