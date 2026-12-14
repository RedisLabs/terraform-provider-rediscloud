package utils_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/RedisLabs/rediscloud-go-api/service/databases"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/RedisLabs/rediscloud-go-api/service/subscriptions"
	"github.com/RedisLabs/rediscloud-go-api/service/transit_gateway/attachments"
	"github.com/stretchr/testify/require"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/utils"
)

func TestWaitForDatabaseToBeActive(t *testing.T) {
	t.Run("returns the active response after temporary absence", func(t *testing.T) {
		fake := testhelpers.NewFakeAPI()
		reads := 0
		fake.Handle("GET /subscriptions/10/databases/42", func(*http.Request) (any, error) {
			reads++
			switch reads {
			case 1:
				return nil, testhelpers.NotFound()
			case 2:
				return databases.Database{Status: redis.String(databases.StatusPending), Name: redis.String("stale")}, nil
			default:
				return databases.Database{Status: redis.String(databases.StatusActive), Name: redis.String("fresh")}, nil
			}
		})
		db, err := utils.WaitForDatabaseToBeActive(t.Context(), 10, 42, testhelpers.NewAPIClient(t, fake), time.Second, true)
		require.NoError(t, err)
		require.Equal(t, "fresh", redis.StringValue(db.Name))
	})
	t.Run("inactive followed by typed not found", func(t *testing.T) {
		fake := testhelpers.NewFakeAPI()
		reads := 0
		fake.Handle("GET /subscriptions/10/databases/42", func(*http.Request) (any, error) {
			reads++
			if reads == 1 {
				return databases.Database{Status: redis.String(databases.StatusPending)}, nil
			}
			return nil, testhelpers.NotFound()
		})
		_, err := utils.WaitForDatabaseToBeActive(t.Context(), 10, 42, testhelpers.NewAPIClient(t, fake), time.Second, false)
		var notFound *databases.NotFound
		require.ErrorAs(t, err, &notFound)
		require.ErrorContains(t, err, "last observed status pending")
	})
	t.Run("fatal error after transient not found", func(t *testing.T) {
		fake := testhelpers.NewFakeAPI()
		reads := 0
		fake.Handle("GET /subscriptions/10/databases/42", func(*http.Request) (any, error) {
			reads++
			if reads == 1 {
				return nil, testhelpers.NotFound()
			}
			return nil, testhelpers.StatusError{Code: http.StatusForbidden, Body: map[string]string{"description": "forbidden"}}
		})
		_, err := utils.WaitForDatabaseToBeActive(t.Context(), 10, 42, testhelpers.NewAPIClient(t, fake), time.Second, true)
		var notFound *databases.NotFound
		require.ErrorContains(t, err, "forbidden")
		require.NotErrorAs(t, err, &notFound)
	})
	t.Run("deadline after typed not found", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			fake := testhelpers.NewFakeAPI()
			fake.Handle("GET /subscriptions/10/databases/42", func(*http.Request) (any, error) {
				return nil, testhelpers.NotFound()
			})
			ctx, cancel := context.WithTimeout(t.Context(), 5500*time.Microsecond)
			defer cancel()
			_, err := utils.WaitForDatabaseToBeActive(ctx, 10, 42, testhelpers.NewAPIClient(t, fake), time.Second, true)
			var notFound *databases.NotFound
			require.ErrorAs(t, err, &notFound)
			require.ErrorIs(t, err, context.DeadlineExceeded)
		})
	})
}

func TestWaitForSubscriptionToBeActivePreservesStatus(t *testing.T) {
	fake := testhelpers.NewFakeAPI()
	reads := 0
	fake.Handle("GET /subscriptions/10", func(*http.Request) (any, error) {
		reads++
		if reads == 1 {
			return subscriptions.Subscription{Status: redis.String(subscriptions.SubscriptionStatusPending)}, nil
		}
		return nil, testhelpers.NotFound()
	})
	err := utils.WaitForSubscriptionToBeActive(t.Context(), 10, testhelpers.NewAPIClient(t, fake), time.Second)
	var notFound *subscriptions.NotFound
	require.ErrorAs(t, err, &notFound)
	require.ErrorContains(t, err, "subscription 10 last observed status pending")
}

type transitGatewayWaitFixture struct {
	fake                *testhelpers.FakeAPI
	taskIDs             []string
	transitGatewayReads int
}

func newTransitGatewayWaitFixture(
	apiPath string,
	apiReads []*attachments.Resource,
) *transitGatewayWaitFixture {
	fixture := &transitGatewayWaitFixture{
		fake:    testhelpers.NewFakeAPI(),
		taskIDs: make([]string, 0, len(apiReads)),
	}

	for i, resource := range apiReads {
		taskID := fmt.Sprintf("tgw-wait-%d", i+1)
		fixture.taskIDs = append(fixture.taskIDs, taskID)
		fixture.fake.Handle("GET /tasks/"+taskID, transitGatewayWaitTaskHandler(taskID, resource))
	}

	fixture.fake.Handle(apiPath, func(_ *http.Request) (any, error) {
		if fixture.transitGatewayReads >= len(fixture.taskIDs) {
			return nil, fmt.Errorf("unexpected Transit Gateway read after %d scripted responses", len(fixture.taskIDs))
		}

		taskID := fixture.taskIDs[fixture.transitGatewayReads]
		fixture.transitGatewayReads++
		return map[string]any{"taskId": taskID}, nil
	})

	return fixture
}

// The SDK reads each task once to wait for completion and again to retrieve the Transit Gateway response.
func transitGatewayWaitTaskHandler(taskID string, resource *attachments.Resource) testhelpers.HandlerFunc {
	taskReads := 0

	return func(_ *http.Request) (any, error) {
		taskReads++
		switch taskReads {
		case 1:
			return &attachments.GetAttachmentsTask{
				ID:     redis.String(taskID),
				Status: redis.String("processing-completed"),
			}, nil
		case 2:
			return &attachments.GetAttachmentsTask{
				ID:     redis.String(taskID),
				Status: redis.String("processing-completed"),
				Response: &attachments.Response{
					Resource: resource,
				},
			}, nil
		default:
			return nil, fmt.Errorf("unexpected third read of task %s", taskID)
		}
	}
}

func (f *transitGatewayWaitFixture) readCount() int {
	reads := 0
	f.fake.WithHandlersPaused(func() {
		reads = f.transitGatewayReads
	})
	return reads
}

func transitGatewayResponse(id int) map[string]any {
	return map[string]any{
		"response": map[string]any{
			"resource": map[string]any{
				"tgws": []map[string]any{{"id": id}},
			},
		},
	}
}

func transitGatewayAttachmentFilterMatcher(
	filter func(tgw *attachments.TransitGatewayAttachment) bool,
) utils.TransitGatewayAttachmentMatcher {
	return func(tgw *attachments.TransitGatewayAttachment) (bool, string, error) {
		if !filter(tgw) {
			return false, "", nil
		}

		return true, utils.TransitGatewayAttachmentWaitStateFound, nil
	}
}

func transitGatewayAttachmentAvailableMatcher(tgwID int) utils.TransitGatewayAttachmentMatcher {
	return func(tgw *attachments.TransitGatewayAttachment) (bool, string, error) {
		if redis.IntValue(tgw.Id) != tgwID {
			return false, "", nil
		}

		status := redis.StringValue(tgw.Status)
		return status == utils.TransitGatewayAttachmentStatusAvailable, status, nil
	}
}

func TestWaitForTransitGatewayAttachmentsToMatchContinuesPastNotFoundChecks(t *testing.T) {
	fake := testhelpers.NewFakeAPI()
	fake.Handle("GET /subscriptions/123/transitGateways", func(_ *http.Request) (any, error) {
		return map[string]any{"taskId": "tgw-get"}, nil
	})

	taskCalls := 0
	refreshes := 0
	fake.Handle("GET /tasks/tgw-get", func(_ *http.Request) (any, error) {
		taskCalls++
		if taskCalls%2 != 0 {
			return map[string]any{"taskId": "tgw-get", "status": "processing-completed"}, nil
		}

		refreshes++
		switch {
		case refreshes <= 21:
			return map[string]any{}, nil
		case refreshes <= 42:
			return transitGatewayResponse(1), nil
		default:
			return transitGatewayResponse(2), nil
		}
	})

	matcher := transitGatewayAttachmentFilterMatcher(func(tgw *attachments.TransitGatewayAttachment) bool {
		return redis.IntValue(tgw.Id) == 2
	})

	matches, err := utils.WaitForTransitGatewayAttachmentsToMatch(
		context.Background(),
		123,
		testhelpers.NewAPIClient(t, fake),
		matcher,
		time.Second,
		subscriptions.SubscriptionDeploymentTypeSingleRegion,
		0,
	)
	require.NoError(t, err)
	require.Len(t, matches, 1)
	require.Equal(t, 2, redis.IntValue(matches[0].Id))
	fake.WithHandlersPaused(func() {
		require.Equal(t, 43, refreshes)
	})
}

func TestWaitForTransitGatewayAttachmentsToMatchReportsLastObservedLifecycleState(t *testing.T) {
	fake := testhelpers.NewFakeAPI()
	fake.Handle("GET /subscriptions/123/transitGateways", func(_ *http.Request) (any, error) {
		return map[string]any{"taskId": "tgw-get"}, nil
	})

	taskReads := 0
	fake.Handle("GET /tasks/tgw-get", func(_ *http.Request) (any, error) {
		taskReads++
		if taskReads%2 != 0 {
			return map[string]any{"taskId": "tgw-get", "status": "processing-completed"}, nil
		}

		return map[string]any{
			"response": map[string]any{
				"resource": map[string]any{
					"tgws": []map[string]any{
						{"id": 790, "status": "available"},
						{"id": 789, "status": "pending"},
						{"id": 791, "status": "failed"},
					},
				},
			},
		}, nil
	})

	_, err := utils.WaitForTransitGatewayAttachmentsToMatch(
		context.Background(),
		123,
		testhelpers.NewAPIClient(t, fake),
		transitGatewayAttachmentAvailableMatcher(789),
		10*time.Millisecond,
		subscriptions.SubscriptionDeploymentTypeSingleRegion,
		0,
	)

	require.Error(t, err)
	require.ErrorContains(t, err, "last state: 'pending'")
}

func TestWaitForTransitGatewayAttachmentsToMatch(t *testing.T) {
	matcherError := errors.New("attachment cannot satisfy the wait condition")

	tests := []struct {
		name             string
		subscriptionType string
		regionID         int
		givenAPIPath     string
		givenAPIReads    []*attachments.Resource
		givenMatcher     utils.TransitGatewayAttachmentMatcher
		success          bool
		wantIDs          []int
		wantError        error
		wantAPIReads     int
	}{
		// These cases should succeed.
		{
			name:             "query returns every matching attachment regardless of lifecycle state",
			subscriptionType: subscriptions.SubscriptionDeploymentTypeSingleRegion,
			regionID:         0,
			givenAPIPath:     "GET /subscriptions/123/transitGateways",
			givenAPIReads: []*attachments.Resource{
				{
					TransitGatewayAttachment: []*attachments.TransitGatewayAttachment{
						{Id: redis.Int(789), Status: redis.String("pending")},
						{Id: redis.Int(789), Status: redis.String("available")},
						{Id: redis.Int(790), Status: redis.String("available")},
					},
				},
			},
			givenMatcher: transitGatewayAttachmentFilterMatcher(func(tgw *attachments.TransitGatewayAttachment) bool {
				return redis.IntValue(tgw.Id) == 789
			}),
			success:      true,
			wantIDs:      []int{789, 789},
			wantError:    nil,
			wantAPIReads: 1,
		},
		{
			name:             "Pro attachment waits through pending until available",
			subscriptionType: subscriptions.SubscriptionDeploymentTypeSingleRegion,
			regionID:         0,
			givenAPIPath:     "GET /subscriptions/123/transitGateways",
			givenAPIReads: []*attachments.Resource{
				{
					TransitGatewayAttachment: []*attachments.TransitGatewayAttachment{
						{Id: redis.Int(789), Status: redis.String("pending")},
					},
				},
				{
					TransitGatewayAttachment: []*attachments.TransitGatewayAttachment{
						{Id: redis.Int(789), Status: redis.String("available")},
					},
				},
			},
			givenMatcher: transitGatewayAttachmentAvailableMatcher(789),
			success:      true,
			wantIDs:      []int{789},
			wantError:    nil,
			wantAPIReads: 2,
		},
		{
			name:             "Active-Active attachment waits through provisioning until available",
			subscriptionType: subscriptions.SubscriptionDeploymentTypeActiveActive,
			regionID:         456,
			givenAPIPath:     "GET /subscriptions/123/regions/456/transitGateways",
			givenAPIReads: []*attachments.Resource{
				nil,
				{
					TransitGatewayAttachment: []*attachments.TransitGatewayAttachment{
						{Id: redis.Int(789), Status: redis.String("available")},
					},
				},
			},
			givenMatcher: transitGatewayAttachmentAvailableMatcher(789),
			success:      true,
			wantIDs:      []int{789},
			wantError:    nil,
			wantAPIReads: 2,
		},

		{
			name:             "matcher error stops polling and remains available to the caller",
			subscriptionType: subscriptions.SubscriptionDeploymentTypeSingleRegion,
			regionID:         0,
			givenAPIPath:     "GET /subscriptions/123/transitGateways",
			givenAPIReads: []*attachments.Resource{
				{
					TransitGatewayAttachment: []*attachments.TransitGatewayAttachment{
						{Id: redis.Int(789), Status: redis.String("unusable")},
					},
				},
			},
			givenMatcher: func(tgw *attachments.TransitGatewayAttachment) (bool, string, error) {
				if redis.IntValue(tgw.Id) == 789 {
					return false, redis.StringValue(tgw.Status), matcherError
				}
				return false, "", nil
			},
			success:      false,
			wantIDs:      nil,
			wantError:    matcherError,
			wantAPIReads: 1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newTransitGatewayWaitFixture(tc.givenAPIPath, tc.givenAPIReads)

			matches, err := utils.WaitForTransitGatewayAttachmentsToMatch(
				context.Background(),
				123,
				testhelpers.NewAPIClient(t, fixture.fake),
				tc.givenMatcher,
				time.Second,
				tc.subscriptionType,
				tc.regionID,
			)

			require.Equal(t, tc.wantAPIReads, fixture.readCount())
			if tc.success {
				require.NoError(t, err)
				actualIDs := make([]int, 0, len(matches))
				for _, tgw := range matches {
					actualIDs = append(actualIDs, redis.IntValue(tgw.Id))
				}
				require.Equal(t, tc.wantIDs, actualIDs)
				return
			}

			require.Error(t, err)
			require.ErrorIs(t, err, tc.wantError)
			require.Nil(t, matches)
		})
	}
}
