package pro

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	rediscloud "github.com/RedisLabs/rediscloud-go-api"
	"github.com/RedisLabs/rediscloud-go-api/service/databases"
	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
)

func TestDatabaseRestoreSourceValidation(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		uris         []string
		env, valid   bool
	}{
		{"two S3 files", "aws-s3", []string{"s3://bucket/a.rdb", "s3://bucket/b.rdb.gz"}, false, true},
		{"two GCS files", "google-blob-storage", []string{"gs://bucket/a.rdb", "gs://bucket/b.rdb"}, false, true},
		{"two Azure files", "azure-blob-storage", []string{"abs://:example@account/a.rdb", "abs://:example@account/b.rdb"}, true, true},
		{"two HTTP files", "http", []string{"https://example.test/a.rdb", "http://example.test/b.rdb"}, false, true},
		{"two FTP files", "ftp", []string{"ftp://example.test/a.rdb", "ftps://example.test/b.rdb"}, false, true},
		{"Redis auth and port", "redis", []string{"redis://:example@source.test:16379"}, true, true},
		{"Redis without auth", "redis", []string{"redis://source.test:16379"}, false, true},
		{"Redis ACL username", "redis", []string{"redis://alice:example@source.test:16379"}, true, false},
		{"Redis needs a port", "redis", []string{"redis://source.test"}, false, false},
		{"Redis requires one source", "redis", []string{"redis://source.test:1234", "redis://other.test:1234"}, false, false},
		{"credential in direct config", "redis", []string{"redis://:example@source.test:16379"}, false, false},
		{"duplicate files", "http", []string{"http://example.test/a.rdb", "http://example.test/a.rdb"}, false, false},
		{"wrong scheme", "ftp", []string{"gs://bucket/a.rdb"}, false, false},
		{"no files", "http", nil, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			list, diags := types.ListValueFrom(t.Context(), types.StringType, tc.uris)
			require.False(t, diags.HasError())
			c := restoreConfig{SourceType: types.StringValue(tc.source), SourceURIs: list}
			got := c.validateURIs(tc.env)
			assert.Equal(t, !tc.valid, got.HasError(), got)
		})
	}
}

func TestDatabaseRestoreInvoke(t *testing.T) {
	const secret = "fixture-only"
	const earlier = "2026-11-12T01:00:00Z"
	const current = "2026-11-12T02:00:00Z"
	for _, tc := range []struct {
		name, source, deployment string
		statuses, times          []string
		postError                bool
		wantError                string
		writes, reads            int
	}{
		{name: "wait for current import", source: "redis", deployment: "single-region", statuses: []string{"succeeded", "succeeded", "importing", "succeeded"}, writes: 1, reads: 4},
		{name: "first restore from two files", source: "http", deployment: "single-region", statuses: []string{"", "succeeded"}, writes: 1, reads: 2},
		{name: "newer success", source: "redis", deployment: "single-region", statuses: []string{"succeeded", "succeeded"}, times: []string{earlier, current}, writes: 1, reads: 2},
		{name: "stale success after start", source: "redis", deployment: "single-region", statuses: []string{"succeeded", "importing", "succeeded", "failed"}, times: []string{earlier, current, earlier, current}, wantError: "data import failed", writes: 1, reads: 4},
		{name: "reject Active-Active", source: "redis", deployment: "active-active", wantError: "single-region Pro subscription"},
		{name: "reject unknown deployment", source: "redis", wantError: "single-region Pro subscription"},
		{name: "failed transfer", source: "redis", deployment: "single-region", statuses: []string{"", "failed"}, wantError: "data import failed", writes: 1, reads: 2},
		{name: "failed dispatch", source: "redis", deployment: "single-region", statuses: []string{""}, postError: true, wantError: "import request failed", writes: 1, reads: 1},
		{name: "active import", source: "redis", deployment: "single-region", statuses: []string{"importing"}, wantError: "already running", reads: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			uris := []string{"redis://:" + secret + "@example.test:16379"}
			if tc.source == "http" {
				uris = []string{"https://backup.test/a.rdb", "https://backup.test/b.rdb.gz"}
			}
			var posts, reads atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case r.URL.Path == "/subscriptions/10" && r.Method == http.MethodGet:
					_, _ = fmt.Fprintf(w, `{"subscriptionId":10,"deploymentType":%q}`, tc.deployment)
				case r.URL.Path == "/subscriptions/10/databases/42/import" && r.Method == http.MethodGet:
					_, _ = fmt.Fprintf(w, `{"taskId":"read-%d","status":"received"}`, reads.Add(1)-1)
				case r.URL.Path == "/subscriptions/10/databases/42/import" && r.Method == http.MethodPost:
					posts.Add(1)
					var body databases.Import
					if err := json.NewDecoder(r.Body).Decode(&body); !assert.NoError(t, err) {
						return
					}
					assert.Equal(t, tc.source, *body.SourceType)
					if assert.Len(t, body.ImportFromURI, len(uris)) {
						for i, uri := range uris {
							assert.Equal(t, uri, *body.ImportFromURI[i])
						}
					}
					_, _ = fmt.Fprint(w, `{"taskId":"dispatch","status":"received"}`)
				case r.URL.Path == "/tasks/dispatch":
					if tc.postError {
						_, _ = fmt.Fprintf(w, `{"taskId":"dispatch","status":"processing-error","description":%q}`, uris[0])
						return
					}
					_, _ = fmt.Fprint(w, `{"taskId":"dispatch","status":"processing-completed"}`)
				case strings.HasPrefix(r.URL.Path, "/tasks/read-"):
					i, err := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/tasks/read-"))
					if err != nil || i >= len(tc.statuses) {
						http.Error(w, "unexpected status read", http.StatusBadRequest)
						return
					}
					result := map[string]string{"status": tc.statuses[i], "failureReason": uris[0]}
					if tc.times != nil {
						result["lastImportTime"] = tc.times[i]
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"taskId": fmt.Sprintf("read-%d", i), "status": "processing-completed", "response": map[string]any{"resourceId": 42, "resource": result}})
				default:
					t.Errorf("unexpected call %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			api, err := rediscloud.NewClient(rediscloud.BaseURL(server.URL), rediscloud.Auth("test", "test"))
			require.NoError(t, err)
			a := databaseRestoreAction{api: &client.ApiClient{Client: api, WaitPollIntervalOverride: time.Millisecond}}
			encoded, err := json.Marshal(uris)
			require.NoError(t, err)
			const variable = "REDISCLOUD_RESTORE_URIS_UNIT"
			t.Setenv(variable, string(encoded))
			var schema action.SchemaResponse
			a.Schema(t.Context(), action.SchemaRequest{}, &schema)
			state := tfsdk.State{Schema: schema.Schema}
			cfg := restoreConfig{DatabaseID: types.StringValue("10/42"), SourceType: types.StringValue(tc.source), SourceURIs: types.ListNull(types.StringType), SourceURIsEnv: types.StringValue(variable)}
			if tc.source == "http" {
				list, diags := types.ListValueFrom(t.Context(), types.StringType, uris)
				require.False(t, diags.HasError())
				cfg.SourceURIs = list
				cfg.SourceURIsEnv = types.StringNull()
			}
			require.False(t, state.Set(t.Context(), &cfg).HasError())
			req := action.InvokeRequest{Config: tfsdk.Config{Schema: schema.Schema, Raw: state.Raw}}
			var resp action.InvokeResponse
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			a.Invoke(ctx, req, &resp)
			if tc.wantError != "" {
				require.True(t, resp.Diagnostics.HasError())
				assert.Contains(t, resp.Diagnostics.Errors()[0].Detail(), tc.wantError)
				assert.NotContains(t, resp.Diagnostics.Errors()[0].Detail(), secret)
			} else {
				require.False(t, resp.Diagnostics.HasError(), resp.Diagnostics)
			}
			assert.EqualValues(t, tc.writes, posts.Load())
			assert.EqualValues(t, tc.reads, reads.Load())
		})
	}
}
