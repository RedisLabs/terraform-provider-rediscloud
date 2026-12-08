package provider_test

import (
	"context"
	"flag"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	rediscloudapi "github.com/RedisLabs/rediscloud-go-api"
	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/pro"
)

var s3Backup = flag.Bool("s3Backup", false, "Run remote backup acceptance tests with AWS credentials that can manage test buckets")

const (
	backupTimeUTC               = "16:00"
	defaultBackupAWSPrincipal   = "arn:aws:iam::168085023892:root"
	remoteBackupConfigDirectory = "testdata/database_remote_backup"
)

func requireS3Backup(t *testing.T) {
	t.Helper()
	if !*s3Backup {
		t.Skip("Enable with -s3Backup using an AWS test account with bucket creation permissions")
	}
}

func runRemoteBackup(t *testing.T, address, region, bucket string) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		subscriptionID, databaseID, err := pro.ToDatabaseId(state.RootModule().Resources[address].Primary.ID)
		if err != nil {
			return err
		}
		api, err := client.GetTestClient()
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute)
		defer cancel()
		cfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion("us-east-1"))
		if err != nil {
			return fmt.Errorf("load AWS config: %w", err)
		}
		s3Client := s3.NewFromConfig(cfg)
		previousFiles, err := listRemoteBackupFiles(ctx, s3Client, bucket)
		if err != nil {
			return err
		}

		if region == "" {
			err = api.Client.Database.Backup(ctx, subscriptionID, databaseID)
		} else {
			err = startActiveActiveRemoteBackup(ctx, subscriptionID, databaseID, region)
		}
		if err != nil {
			return fmt.Errorf("start backup for %s: %w", address, err)
		}

		wait := retry.StateChangeConf{
			Pending:      []string{"pending"},
			Target:       []string{"uploaded"},
			Timeout:      5 * time.Minute,
			PollInterval: 10 * time.Second,
			Refresh: func() (interface{}, string, error) {
				files, err := listRemoteBackupFiles(ctx, s3Client, bucket)
				if err != nil {
					return nil, "", err
				}
				for key, size := range files {
					if _, exists := previousFiles[key]; !exists {
						t.Logf("Verified RDB s3://%s/%s (%d bytes)", bucket, key, size)
						return key, "uploaded", nil
					}
				}
				return bucket, "pending", nil
			},
		}
		if _, err = wait.WaitForStateContext(ctx); err != nil {
			return fmt.Errorf("wait for new RDB in s3://%s/backup/: %w", bucket, err)
		}
		return nil
	}
}

func listRemoteBackupFiles(ctx context.Context, s3Client *s3.Client, bucket string) (map[string]int64, error) {
	pages := s3.NewListObjectsV2Paginator(s3Client, &s3.ListObjectsV2Input{
		Bucket: aws.String(bucket),
		Prefix: aws.String("backup/"),
	})
	files := make(map[string]int64)
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("list RDB files in s3://%s/backup/: %w", bucket, err)
		}
		for _, object := range page.Contents {
			key, size := aws.ToString(object.Key), aws.ToInt64(object.Size)
			if size > 0 && (strings.HasSuffix(key, ".rdb") || strings.HasSuffix(key, ".rdb.gz")) {
				files[key] = size
			}
		}
	}
	return files, nil
}

func TestListRemoteBackupFiles(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if r.URL.Path != "/test-bucket" || query.Get("prefix") != "backup/" || query.Get("list-type") != "2" {
			t.Errorf("unexpected S3 list request: %s", r.URL.RequestURI())
		}
		w.Header().Set("Content-Type", "application/xml")
		var body string
		switch query.Get("continuation-token") {
		case "":
			body = `<ListBucketResult><IsTruncated>true</IsTruncated><NextContinuationToken>next</NextContinuationToken>
                <Contents><Key>backup/a.rdb</Key><Size>10</Size></Contents>
                <Contents><Key>backup/empty.rdb</Key><Size>0</Size></Contents>
                <Contents><Key>backup/log</Key><Size>20</Size></Contents></ListBucketResult>`
		case "next":
			body = `<ListBucketResult><IsTruncated>false</IsTruncated>
                <Contents><Key>backup/b.rdb.gz</Key><Size>30</Size></Contents></ListBucketResult>`
		default:
			t.Errorf("unexpected continuation token: %s", query.Get("continuation-token"))
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if _, err := io.WriteString(w, body); err != nil {
			t.Errorf("write S3 list response: %v", err)
		}
	}))
	defer server.Close()
	s3Client := s3.New(s3.Options{
		Region: "us-east-1", BaseEndpoint: aws.String(server.URL),
		UsePathStyle: true, Credentials: aws.AnonymousCredentials{},
	})
	files, err := listRemoteBackupFiles(t.Context(), s3Client, "test-bucket")
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]int64{"backup/a.rdb": 10, "backup/b.rdb.gz": 30}; !maps.Equal(files, want) {
		t.Errorf("RDB files = %v, want %v", files, want)
	}
}

func startActiveActiveRemoteBackup(ctx context.Context, subscriptionID, databaseID int, region string) error {
	base, err := url.Parse(os.Getenv(rediscloudapi.RedisCloudUrlEnvVar))
	if err != nil || base.Scheme != "https" || base.Host == "" || base.User != nil {
		return fmt.Errorf("%s must be a valid HTTPS URL", rediscloudapi.RedisCloudUrlEnvVar)
	}
	backupPath := base.JoinPath("subscriptions", strconv.Itoa(subscriptionID), "databases", strconv.Itoa(databaseID), "backup").Path
	api, err := rediscloudapi.NewClient(
		rediscloudapi.BaseURL(base.String()),
		rediscloudapi.Transporter(activeActiveBackupTransport{path: backupPath, region: region}),
	)
	if err != nil {
		return err
	}
	return api.Database.Backup(ctx, subscriptionID, databaseID)
}

type activeActiveBackupTransport struct {
	path   string
	region string
}

func (transport activeActiveBackupTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	// The SDK waits for the backup task but sends no body. Active-Active requires regionName.
	if request.Method == http.MethodPost && request.URL.Path == transport.path {
		request = request.Clone(request.Context())
		body := `{"regionName":` + strconv.Quote(transport.region) + `}`
		request.Body = io.NopCloser(strings.NewReader(body))
		request.ContentLength = int64(len(body))
		request.Header.Set("Content-Type", "application/json")
	}
	return http.DefaultTransport.RoundTrip(request)
}
