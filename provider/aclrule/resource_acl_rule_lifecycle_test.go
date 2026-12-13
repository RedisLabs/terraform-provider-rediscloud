package aclrule_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/RedisLabs/rediscloud-go-api/service/access_control_lists/redis_rules"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/require"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/aclrule"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
)

func TestAclRuleLifecycle(t *testing.T) {
	fake := testhelpers.NewFakeAPI()
	var stored *redis_rules.CreateRedisRuleRequest
	var mutations []string
	fake.Handle("POST /acl/redisRules", func(req *http.Request) (any, error) {
		stored = &redis_rules.CreateRedisRuleRequest{}
		if err := json.NewDecoder(req.Body).Decode(stored); err != nil {
			return nil, err
		}
		mutations = append(mutations, req.Method)
		return fake.RegisterTask("createRedisRule", 42), nil
	})
	fake.Handle("GET /acl/redisRules", func(*http.Request) (any, error) {
		if stored == nil {
			return redis_rules.ListRedisRulesResponse{}, nil
		}
		return aclRuleList(42, redis.StringValue(stored.Name), redis.StringValue(stored.RedisRule), redis_rules.StatusActive), nil
	})
	fake.Handle("PUT /acl/redisRules/42", func(req *http.Request) (any, error) {
		if stored == nil {
			return nil, testhelpers.NotFound()
		}
		if err := json.NewDecoder(req.Body).Decode(stored); err != nil {
			return nil, err
		}
		mutations = append(mutations, req.Method)
		return fake.RegisterTask("updateRedisRule", 42), nil
	})
	fake.Handle("DELETE /acl/redisRules/42", func(req *http.Request) (any, error) {
		stored = nil
		mutations = append(mutations, req.Method)
		return fake.RegisterTask("deleteRedisRule", 42), nil
	})

	const address = "test_acl_rule.reader"
	resource.UnitTest(t, resource.TestCase{
		ProtoV5ProviderFactories: testhelpers.FrameworkProviderFactories(testhelpers.NewAPIClient(t, fake), aclrule.NewAclRuleResource),
		Steps: []resource.TestStep{
			{
				ConfigFile: config.StaticFile("testdata/resource_lifecycle.tf"),
				ConfigVariables: config.Variables{
					"rule": config.StringVariable("+get ~*"),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(address, "id", "42"),
					resource.TestCheckResourceAttr(address, "name", "reader"),
					resource.TestCheckResourceAttr(address, "rule", "+get ~*"),
				),
			},
			{
				ConfigFile: config.StaticFile("testdata/resource_lifecycle.tf"),
				ConfigVariables: config.Variables{
					"rule": config.StringVariable("+get ~cache:*"),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(address, "id", "42"),
					resource.TestCheckResourceAttr(address, "name", "reader"),
					resource.TestCheckResourceAttr(address, "rule", "+get ~cache:*"),
				),
			},
			{
				ConfigFile: config.StaticFile("testdata/resource_lifecycle.tf"),
				ConfigVariables: config.Variables{
					"rule": config.StringVariable("+get ~cache:*"),
				},
				ResourceName:      address,
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
	fake.WithHandlersPaused(func() {
		require.Equal(t, []string{http.MethodPost, http.MethodPut, http.MethodDelete}, mutations)
		require.Nil(t, stored)
	})
}
