package unit_test

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// A key needs a grant, and the configuration must be rejected while it is checked and planned, not when
// Terraform has begun to apply it. There is no provider block: validation fails before it is configured.
func TestIrisKeyWithoutGrantsIsRejectedBeforeApply(t *testing.T) {
	resource.UnitTest(t, resource.TestCase{Steps: []resource.TestStep{{
		ProtoV6ProviderFactories: factories(t),
		ConfigFile:               config.StaticFile("testdata/key_without_grants.tf"),
		PlanOnly:                 true,
		ExpectError:              regexp.MustCompile("(?s)Missing API key grants.*At least one grant block is required"),
	}}})
}
