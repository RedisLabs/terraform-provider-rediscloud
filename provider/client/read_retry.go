package client

import (
	"context"
	"errors"
	"strings"
	"time"
)

// ReadWith500Retries retries a read at most twice within the caller's deadline.
func ReadWith500Retries[T any](ctx context.Context, api *ApiClient, read func() (T, error)) (T, error) {
	var failures []error
	for {
		if err := ctx.Err(); err != nil {
			var zero T
			return zero, err
		}
		value, err := read()
		if err == nil || !isRead500(err) {
			return value, err
		}
		failures = append(failures, err)
		if len(failures) == 3 {
			return value, errors.Join(failures...)
		}
		select {
		case <-ctx.Done():
			return value, ctx.Err()
		case <-time.After(api.WaitPollInterval(10 * time.Second)):
		}
	}
}

func isRead500(err error) bool {
	var taskError interface{ StatusCode() string }
	if errors.As(err, &taskError) {
		return taskError.StatusCode() == "500"
	}
	// The SDK's direct HTTP error is internal. Match its status field before the response body.
	operation, statusAndBody, _ := strings.Cut(err.Error(), ": ")
	return strings.HasPrefix(operation, "failed to ") && strings.HasPrefix(statusAndBody, "500 - ")
}
