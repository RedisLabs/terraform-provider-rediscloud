package pro_test

import (
	"encoding/json"
	"net/http"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/pro"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
)

func TestDataSourceRedisCloudProDatabase_lookup(t *testing.T) {
	fake := testhelpers.NewFakeAPI()
	fake.Handle("GET /subscriptions/1/databases", func(r *http.Request) (any, error) {
		var page []json.RawMessage
		switch r.URL.Query().Get("offset") {
		case "0":
			page = []json.RawMessage{
				json.RawMessage(`{"databaseId":7,"name":"target","activeActiveRedis":true,"protocol":"redis","region":"us-east-1"}`),
				json.RawMessage(`{"databaseId":8,"name":"other","protocol":"redis","region":"us-east-1"}`),
			}
		case "100":
			page = []json.RawMessage{json.RawMessage(`{"databaseId":42,"name":"target","protocol":"redis","region":"us-east-1"}`)}
		default:
			page = []json.RawMessage{}
		}
		return map[string]any{"subscription": []map[string]any{{"subscriptionId": 1, "databases": page}}}, nil
	})
	fake.Handle("GET /subscriptions/1/databases/8", func(*http.Request) (any, error) {
		return json.RawMessage(`{
			"databaseId":8,"name":"other","protocol":"redis","region":"us-east-1",
			"datasetSizeInGb":0.75,"redisVersion":"8.4",
			"security":{"enableTls":true,"sourceIps":["192.0.2.0/24"]},
			"replicaOf":{"endpoints":["redis://primary.example:6379"]},
			"clustering":{"regexRules":[{"ordinal":0,"pattern":"(?<tag>.*)"}]}
		}`), nil
	})
	fake.Handle("GET /subscriptions/1/databases/8/tags", func(*http.Request) (any, error) {
		return json.RawMessage(`{"tags":[]}`), nil
	})
	fake.Handle("GET /subscriptions/1/databases/42", func(*http.Request) (any, error) {
		return json.RawMessage(`{"databaseId":42,"name":"target","protocol":"redis","region":"us-east-1","modules":[{"name":"RedisJSON"}]}`), nil
	})
	fake.Handle("GET /subscriptions/1/databases/42/tags", func(*http.Request) (any, error) {
		return json.RawMessage(`{"tags":[{"key":"team","value":"platform"}]}`), nil
	})
	for endpoint, status := range map[string]string{"backup": "success", "import": "failed"} {
		fake.Handle("GET /subscriptions/1/databases/{dbID}/"+endpoint, func(r *http.Request) (any, error) {
			if r.PathValue("dbID") == "8" {
				return fake.RegisterResourceTask(endpoint, map[string]string{"status": status}), nil
			}
			return nil, testhelpers.NotFound()
		})
	}

	const lookup = "data.test_database.example"
	checkStatus := func(field, status string) statecheck.StateCheck {
		response := knownvalue.ObjectPartial(map[string]knownvalue.Check{
			"status": knownvalue.StringExact(status),
		})
		result := knownvalue.ObjectExact(map[string]knownvalue.Check{
			"response": knownvalue.SetExact([]knownvalue.Check{response}),
			"error":    knownvalue.SetSizeExact(0),
		})
		return statecheck.ExpectKnownValue(lookup, tfjsonpath.New(field), knownvalue.SetExact([]knownvalue.Check{result}))
	}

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
				statecheck.ExpectKnownValue(lookup, tfjsonpath.New("latest_backup_status"), knownvalue.SetSizeExact(0)),
				statecheck.ExpectKnownValue(lookup, tfjsonpath.New("latest_import_status"), knownvalue.SetSizeExact(0)),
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
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(lookup, "enable_tls", "true"),
				resource.TestCheckResourceAttr(lookup, "dataset_size_in_gb", "0.75"),
				resource.TestCheckResourceAttr(lookup, "redis_version", "8.4"),
				resource.TestCheckTypeSetElemAttr(lookup, "source_ips.*", "192.0.2.0/24"),
				resource.TestCheckTypeSetElemAttr(lookup, "replica_of.*", "redis://primary.example:6379"),
				resource.TestCheckResourceAttr(lookup, "hashing_policy.0", "(?<tag>.*)"),
			),
			ConfigStateChecks: []statecheck.StateCheck{
				checkStatus("latest_backup_status", "success"),
				checkStatus("latest_import_status", "failed"),
			},
		},
		{
			ConfigFile:  file,
			ExpectError: regexp.MustCompile("Your query returned more than one result"),
		},
		{
			ConfigFile:  config.StaticFile("testdata/pro_database_configured_id.tf"),
			ExpectError: regexp.MustCompile("Invalid or unknown key"),
		},
		{
			ConfigFile:  config.StaticFile("testdata/pro_database_unknown_id.tf"),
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
		ProtoV6ProviderFactories: testhelpers.FrameworkDataSourceProviderFactories(testhelpers.NewAPIClient(t, fake), pro.NewProDatabaseDataSource),
		Steps:                    steps,
	})
}
