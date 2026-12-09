package pro_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	rediscloudApi "github.com/RedisLabs/rediscloud-go-api"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
)

func TestDataSourceRedisCloudProDatabase_lookup(t *testing.T) {
	const target = `{"databaseId":42,"name":"target","protocol":"redis","region":"us-east-1"}`
	mux := http.NewServeMux()
	mux.HandleFunc("GET /subscriptions/1/databases", func(w http.ResponseWriter, r *http.Request) {
		var page string
		switch r.URL.Query().Get("offset") {
		case "0":
			page = `{"databaseId":7,"name":"target","activeActiveRedis":true,"protocol":"redis","region":"us-east-1"},
			        {"databaseId":8,"name":"other","protocol":"redis","region":"us-east-1"}`
		case "100":
			page = target
		}
		_, _ = fmt.Fprintf(w, `{"subscription":[{"subscriptionId":1,"databases":[%s]}]}`, page)
	})
	mux.HandleFunc("GET /subscriptions/1/databases/8", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `{"databaseId":8,"name":"other","protocol":"redis","region":"us-east-1","security":{"enableTls":true}}`)
	})
	mux.HandleFunc("GET /subscriptions/1/databases/8/tags", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `{"tags":[]}`)
	})
	mux.HandleFunc("GET /subscriptions/1/databases/42", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `{"databaseId":42,"name":"target","protocol":"redis","region":"us-east-1","modules":[{"name":"RedisJSON"}]}`)
	})
	mux.HandleFunc("GET /subscriptions/1/databases/42/tags", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `{"tags":[{"key":"team","value":"platform"}]}`)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	t.Setenv(rediscloudApi.RedisCloudUrlEnvVar, server.URL)
	t.Setenv(rediscloudApi.AccessKeyEnvVar, "unused")
	t.Setenv(rediscloudApi.SecretKeyEnvVar, "unused")

	const lookup = "data.rediscloud_database.example"
	file := config.StaticFile("testdata/pro_database_lookup.tf")
	steps := []resource.TestStep{
		{
			ConfigFile: file,
			ConfigVariables: config.Variables{
				"db_id":    config.IntegerVariable(42),
				"name":     config.StringVariable("target"),
				"protocol": config.StringVariable("redis"),
				"region":   config.StringVariable("us-east-1"),
			},
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectUnknownOutputValue("alert_count"),
					plancheck.ExpectUnknownOutputValue("module_names"),
					plancheck.ExpectUnknownOutputValue("backup_status"),
					plancheck.ExpectUnknownOutputValue("tags"),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(lookup, tfjsonpath.New("source_ips"), knownvalue.SetSizeExact(0)),
				statecheck.ExpectKnownValue(lookup, tfjsonpath.New("replica_of"), knownvalue.SetSizeExact(0)),
			},
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(lookup, "subscription_id", "001"),
				resource.TestCheckResourceAttr(lookup, "enable_tls", "false"),
				resource.TestCheckResourceAttr(lookup, "id", "1/42"),
				resource.TestCheckOutput("module_names", "RedisJSON"),
				resource.TestCheckResourceAttr(lookup, "tags.team", "platform"),
			),
		},
		{
			ConfigFile: file,
			ConfigVariables: config.Variables{
				"db_id":    config.IntegerVariable(0),
				"name":     config.StringVariable("target"),
				"protocol": config.StringVariable(""),
				"region":   config.StringVariable(""),
			},
			Check: resource.TestCheckResourceAttr(lookup, "id", "1/42"),
		},
		{
			ConfigFile:      file,
			ConfigVariables: config.Variables{"db_id": config.IntegerVariable(8)},
			Check:           resource.TestCheckResourceAttr(lookup, "enable_tls", "true"),
		},
		{
			ConfigFile:  file,
			ExpectError: regexp.MustCompile("Your query returned more than one result"),
		},
		{
			ConfigFile:  config.StaticFile("testdata/pro_database_configured_id.tf"),
			ExpectError: regexp.MustCompile("Invalid or unknown key"),
		},
	}

	// Each selector contradicts the other inputs in turn. Database 7 is an
	// Active-Active database with an otherwise matching name, protocol and region.
	for _, filters := range []config.Variables{
		{"db_id": config.IntegerVariable(7)},
		{"db_id": config.IntegerVariable(8), "name": config.StringVariable("target")},
		{"db_id": config.IntegerVariable(42), "name": config.StringVariable("other")},
		{"db_id": config.IntegerVariable(42), "protocol": config.StringVariable("memcached")},
		{"db_id": config.IntegerVariable(42), "region": config.StringVariable("eu-west-1")},
	} {
		steps = append(steps, resource.TestStep{
			ConfigFile:      file,
			ConfigVariables: filters,
			ExpectError:     regexp.MustCompile("Your query returned no results"),
		})
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV5ProviderFactories: testhelpers.ProtoV5ProviderFactories(),
		Steps:                    steps,
	})
}
