package aclrule_test

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gomodule/redigo/redis"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/envchecks"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/testhelpers"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/utils"
)

func TestAccResourceRedisCloudAclRule_sdkStateCompatibility_boundKeys(t *testing.T) {
	t.Setenv("TF_ACC_PROVIDER_NAMESPACE", "redislabs")
	name := utils.RandomWithPrefix()
	password := rand.Text() + "aA1!"
	variables := func(pattern string) config.Variables {
		return config.Variables{
			"name":          config.StringVariable(name),
			"rule":          config.StringVariable("+get +set " + pattern),
			"user_password": config.StringVariable(password),
		}
	}

	fixture := utils.GetTestConfig(t, "testdata/resource_basic.tf") + utils.GetTestConfig(t, "testdata/bound_rule.tf")
	ruleID := statecheck.CompareValue(compare.ValuesSame())
	roleID := statecheck.CompareValue(compare.ValuesSame())
	identityChecks := func() []statecheck.StateCheck {
		return []statecheck.StateCheck{
			ruleID.AddStateValue(aclRuleResourceName, tfjsonpath.New("id")),
			roleID.AddStateValue("rediscloud_acl_role.test", tfjsonpath.New("id")),
		}
	}

	resource.Test(t, resource.TestCase{
		PreCheck: envchecks.ComposePreChecks(t, envchecks.RedisCloudCheck),
		CheckDestroy: resource.ComposeAggregateTestCheckFunc(
			testAccCheckAclRuleDestroy, testhelpers.CheckProSubscriptionDestroy,
		),
		Steps: []resource.TestStep{
			{
				ExternalProviders: map[string]resource.ExternalProvider{
					"rediscloud": {Source: "RedisLabs/rediscloud", VersionConstraint: "= 2.20.0"},
				},
				Config:            fixture,
				ConfigVariables:   variables("~*"),
				ConfigStateChecks: identityChecks(),
				Check:             checkBoundRuleKeys(t, name+"-user", password, false),
			},
			{
				ProtoV5ProviderFactories: testhelpers.ProtoV5ProviderFactories(),
				Config:                   fixture,
				ConfigVariables:          variables("~*"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				ProtoV5ProviderFactories: testhelpers.ProtoV5ProviderFactories(),
				Config:                   fixture,
				ConfigVariables:          variables("~dummy:*"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(aclRuleResourceName, plancheck.ResourceActionUpdate),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				ConfigStateChecks: identityChecks(),
				Check:             checkBoundRuleKeys(t, name+"-user", password, true),
			},
		},
	})
}

func checkBoundRuleKeys(t *testing.T, username, password string, narrowed bool) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		db := s.RootModule().Resources["rediscloud_subscription_database.test"].Primary.Attributes
		subID, err := strconv.Atoi(db["subscription_id"])
		if err != nil {
			return fmt.Errorf("subscription_id: %w", err)
		}
		dbID, err := strconv.Atoi(db["db_id"])
		if err != nil {
			return fmt.Errorf("db_id: %w", err)
		}
		cert, err := client.MustTestClient(t).Client.Database.GetCertificate(t.Context(), subID, dbID)
		if err != nil {
			return err
		}
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM([]byte(cert.PublicCertificatePEMString)) {
			return errors.New("invalid database CA certificate")
		}

		// ACL changes can reach the database after the control plane reports active.
		return retry.RetryContext(t.Context(), 2*time.Minute, func() *retry.RetryError {
			conn, err := redis.DialContext(t.Context(), "tcp", db["public_endpoint"],
				redis.DialUseTLS(true), redis.DialTLSConfig(&tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots}),
				redis.DialUsername(username), redis.DialPassword(password),
				redis.DialConnectTimeout(5*time.Second), redis.DialReadTimeout(5*time.Second), redis.DialWriteTimeout(5*time.Second))
			if err != nil {
				return retry.RetryableError(err)
			}
			defer func() { _ = conn.Close() }()
			if err := verifyBoundRuleKeys(t.Context(), conn, narrowed); err != nil {
				return retry.RetryableError(err)
			}
			return nil
		})
	}
}

func verifyBoundRuleKeys(ctx context.Context, conn redis.Conn, narrowed bool) error {
	for _, key := range []string{"dummy:one", "other:one"} {
		want := "seed-" + key
		if !narrowed {
			if _, err := redis.DoContext(conn, ctx, "SET", key, want); err != nil {
				return fmt.Errorf("SET %s: %w", key, err)
			}
		}
		got, err := redis.String(redis.DoContext(conn, ctx, "GET", key))
		if narrowed && key == "other:one" {
			if err == nil {
				return fmt.Errorf("GET %s: expected NOPERM, got %q", key, got)
			}
			var reply redis.Error
			if !errors.As(err, &reply) || !strings.HasPrefix(string(reply), "NOPERM ") {
				return fmt.Errorf("GET %s: expected NOPERM: %w", key, err)
			}
			continue
		}
		if err != nil {
			return fmt.Errorf("GET %s: %w", key, err)
		}
		if got != want {
			return fmt.Errorf("GET %s: got %q, want %q", key, got, want)
		}
	}
	return nil
}
