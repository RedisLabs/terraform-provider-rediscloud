package client

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recordingTransport struct{ requests int }

func (r *recordingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	r.requests++
	return &http.Response{StatusCode: http.StatusNoContent, Body: http.NoBody}, nil
}

type closeTracker struct {
	io.Reader
	closed bool
}

func (c *closeTracker) Close() error { c.closed = true; return nil }

func TestRequireCloudCredentials(t *testing.T) {
	for name, headers := range map[string]map[string]string{
		"neither":    {},
		"no secret":  {"X-Api-Key": "key"},
		"no key":     {"X-Api-Secret-Key": "secret"},
		"empty pair": {"X-Api-Key": "", "X-Api-Secret-Key": ""},
	} {
		t.Run(name, func(t *testing.T) {
			next := &recordingTransport{}
			body := &closeTracker{Reader: strings.NewReader("{}")}
			request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "https://api.example.com/v1/subscriptions", body)
			require.NoError(t, err)
			for header, value := range headers {
				request.Header.Set(header, value)
			}
			response, err := RequireCloudCredentials(next).RoundTrip(request)
			if response != nil {
				_ = response.Body.Close()
			}
			require.ErrorIs(t, err, ErrMissingCloudCredentials)
			require.Nil(t, response)
			assert.Zero(t, next.requests, "the request must not be sent")
			assert.True(t, body.closed, "a failed round trip still closes the request body")
		})
	}
	t.Run("both present", func(t *testing.T) {
		next := &recordingTransport{}
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://api.example.com/v1/payment-methods", nil)
		require.NoError(t, err)
		request.Header.Set("X-Api-Key", "key")
		request.Header.Set("X-Api-Secret-Key", "secret")
		response, err := RequireCloudCredentials(next).RoundTrip(request)
		require.NoError(t, err)
		defer func() { _ = response.Body.Close() }()
		assert.Equal(t, http.StatusNoContent, response.StatusCode)
		assert.Equal(t, 1, next.requests)
	})
}
