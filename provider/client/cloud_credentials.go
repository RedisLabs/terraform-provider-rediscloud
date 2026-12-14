package client

import (
	"fmt"
	"net/http"

	rediscloudApi "github.com/RedisLabs/rediscloud-go-api"
)

// ErrMissingCloudCredentials is returned for a Redis Cloud API request that has no
// key or no secret to authenticate with.
var ErrMissingCloudCredentials = fmt.Errorf("the Redis Cloud API credentials are not configured: set api_key and secret_key in the provider block, or the %s and %s environment variables. Configurations that only use Iris with bearer tokens need neither, but this operation calls the Redis Cloud API",
	rediscloudApi.AccessKeyEnvVar, rediscloudApi.SecretKeyEnvVar)

// RequireCloudCredentials wraps the transport of the Redis Cloud API client so that
// a request without credentials fails with ErrMissingCloudCredentials before it is
// sent. A configuration that uses only Iris may omit the Cloud credentials, so the
// provider cannot reject their absence when it is configured. Without this check, a
// Cloud resource in a mixed configuration would send empty authentication headers
// and fail with an opaque authorisation error from the API.
//
// The client adds its credentials to the request before it calls the transport, so
// this wrapper sees exactly what would be sent.
func RequireCloudCredentials(next http.RoundTripper) http.RoundTripper {
	return roundTripperFunc(func(request *http.Request) (*http.Response, error) {
		if request.Header.Get("X-Api-Key") == "" || request.Header.Get("X-Api-Secret-Key") == "" {
			// A RoundTripper must close the request body, even when it fails.
			if request.Body != nil {
				_ = request.Body.Close()
			}
			return nil, ErrMissingCloudCredentials
		}
		return next.RoundTrip(request)
	})
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}
