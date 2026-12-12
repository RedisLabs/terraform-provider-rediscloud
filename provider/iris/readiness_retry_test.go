package iris

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
)

func TestReadinessRetryableResponses(t *testing.T) {
	for _, status := range []int{404, 408, 429, 500, 502, 503, 504, 520, 521, 522, 523, 524} {
		require.True(t, retryableStoreRead(&client.IrisHTTPError{StatusCode: status}))
	}
	for _, status := range []int{400, 401, 403, 409, 422, 501} {
		require.False(t, retryableStoreRead(&client.IrisHTTPError{StatusCode: status}))
	}
	require.False(t, retryableStoreRead(context.Canceled))
	require.True(t, retryableStoreRead(context.DeadlineExceeded))
}

// A connection closed or a body cut off mid-response says nothing about the
// store, so the read is repeated. Responses the client rejects as malformed stay
// fatal because a repeat cannot fix them.
func TestReadinessRetriesDroppedResponses(t *testing.T) {
	for name, err := range map[string]error{
		"truncated body":   fmt.Errorf("read Iris response failed: %w", io.ErrUnexpectedEOF),
		"closed before":    &url.Error{Op: "Get", URL: "https://iris.example.com", Err: io.EOF},
		"connection reset": fmt.Errorf("iris request failed: %w", &url.Error{Op: "Get", URL: "https://iris.example.com", Err: syscall.ECONNRESET}),
	} {
		require.True(t, retryableStoreRead(err), name)
	}
	require.False(t, retryableStoreRead(errors.New("iris returned an invalid JSON object")))
}

func TestReadinessSurvivesTruncatedResponse(t *testing.T) {
	fastReadiness(t, time.Minute)
	calls := 0
	r := testResource(t, "iris_agent_memory", func(w http.ResponseWriter, req *http.Request) {
		calls++
		if calls == 1 {
			// Promise more bytes than are sent; the server then drops the connection.
			w.Header().Set("Content-Length", "100")
			_, _ = w.Write([]byte(`{"storeId":`))
			return
		}
		assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{"storeId": "store-1", "state": "READY"}))
	}).(*agentMemoryResource)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	current, err := r.read(ctx, &AgentMemoryModel{Timeouts: nullTimeouts(), Summarization: types.ObjectNull(summarizationAttrTypes), Ownership: types.ObjectNull(ownershipAttrTypes), ID: types.StringValue("store-1")}, true)
	require.NoError(t, err)
	require.Equal(t, "READY", *current.State)
	require.Equal(t, 2, calls)
}

func TestReadinessSurvivesInitialNotFound(t *testing.T) {
	fastReadiness(t, time.Minute)
	calls := 0
	r := testResource(t, "iris_agent_memory", func(w http.ResponseWriter, req *http.Request) {
		calls++
		if calls == 1 {
			irisNotFound(w)
			return
		}
		assert.Equal(t, http.MethodGet, req.Method)
		assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{"storeId": "store-1", "state": "READY"}))
	}).(*agentMemoryResource)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	current, err := r.read(ctx, &AgentMemoryModel{Timeouts: nullTimeouts(), Summarization: types.ObjectNull(summarizationAttrTypes), Ownership: types.ObjectNull(ownershipAttrTypes), ID: types.StringValue("store-1")}, true)
	require.NoError(t, err)
	require.Equal(t, "READY", *current.State)
	require.Equal(t, 2, calls)
}

// fastReadiness shortens the readiness polling for one test and restores it
// afterwards, so a test does not wait out the real five-second interval.
func fastReadiness(t *testing.T, grace time.Duration) {
	t.Helper()
	interval, previousGrace := readinessPollInterval, absentStoreGrace
	readinessPollInterval, absentStoreGrace = 5*time.Millisecond, grace
	t.Cleanup(func() { readinessPollInterval, absentStoreGrace = interval, previousGrace })
}

// A store that Iris keeps reporting as not found has been deleted, so the wait ends
// after the grace period and not after the whole operation deadline. The error is
// not a not-found response, or a caller could mistake it for a store to forget.
func TestReadinessStopsWhenTheStoreStaysAbsent(t *testing.T) {
	fastReadiness(t, 50*time.Millisecond)
	var calls atomic.Int32
	r := testResource(t, "iris_agent_memory", func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		irisNotFound(w)
	}).(*agentMemoryResource)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	start := time.Now()
	_, err := r.read(ctx, &AgentMemoryModel{Timeouts: nullTimeouts(), Summarization: types.ObjectNull(summarizationAttrTypes), Ownership: types.ObjectNull(ownershipAttrTypes), ID: types.StringValue("store-1")}, true)
	require.ErrorContains(t, err, "still not found in Iris")
	require.False(t, client.IrisNotFound(err))
	require.Less(t, time.Since(start), 10*time.Second)
	require.Greater(t, calls.Load(), int32(1))
}

// A 404 that does not come from Iris, such as a gateway that cannot route the
// request, says nothing about the store, so it is not counted against the absence
// grace period either: only the operation deadline ends the wait.
func TestReadinessDoesNotCountAGatewayNotFoundAsAbsence(t *testing.T) {
	fastReadiness(t, 30*time.Millisecond)
	var calls atomic.Int32
	r := testResource(t, "iris_agent_memory", func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) <= 30 {
			http.Error(w, "404 page not found", http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"storeId": "store-1", "state": "READY"})
	}).(*agentMemoryResource)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	current, err := r.read(ctx, &AgentMemoryModel{Timeouts: nullTimeouts(), Summarization: types.ObjectNull(summarizationAttrTypes), Ownership: types.ObjectNull(ownershipAttrTypes), ID: types.StringValue("store-1")}, true)
	require.NoError(t, err)
	require.Equal(t, "READY", *current.State)
	require.Greater(t, calls.Load(), int32(30))
}

// Failures other than absence say nothing about the store, so they are not counted
// against the grace period and only the operation deadline ends them.
func TestReadinessKeepsRetryingTransientFailuresPastTheAbsenceGrace(t *testing.T) {
	fastReadiness(t, 30*time.Millisecond)
	const failures = 30
	var calls atomic.Int32
	r := testResource(t, "iris_agent_memory", func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) <= failures {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"storeId": "store-1", "state": "READY"})
	}).(*agentMemoryResource)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	current, err := r.read(ctx, &AgentMemoryModel{Timeouts: nullTimeouts(), Summarization: types.ObjectNull(summarizationAttrTypes), Ownership: types.ObjectNull(ownershipAttrTypes), ID: types.StringValue("store-1")}, true)
	require.NoError(t, err)
	require.Equal(t, "READY", *current.State)
	require.Equal(t, int32(failures+1), calls.Load())
}
