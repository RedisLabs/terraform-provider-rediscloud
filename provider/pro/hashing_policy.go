package pro

import "github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

// These ordered rules are the Redis Cloud API's built-in Standard hashing policy.
const (
	defaultRegexRuleWithTag   = `.*\{(?<tag>.*)\}.*`
	defaultRegexRuleEntireKey = `(?<tag>.*)`
)

func isDefaultRegexRules(rules []string) bool {
	return len(rules) == 2 && rules[0] == defaultRegexRuleWithTag && rules[1] == defaultRegexRuleEntireKey
}

// configuredHashingPolicy distinguishes an explicit empty list from an omitted,
// null, or unknown policy, which must not request a reset of existing rules.
func configuredHashingPolicy(d *schema.ResourceData) ([]string, bool) {
	config := d.GetRawConfig()
	if config.IsNull() || !config.IsKnown() {
		return nil, false
	}
	policy := config.GetAttr("hashing_policy")
	if policy.IsNull() || !policy.IsWhollyKnown() {
		return nil, false
	}

	rules := make([]string, policy.LengthInt())
	for i, rule := range policy.AsValueSlice() {
		rules[i] = rule.AsString()
	}
	return rules, true
}

// isHashingPolicyExplicitlyCleared reports whether an explicit [] clears a
// previously nonempty policy. Omitted, null, and unknown values preserve the
// policy, and an already-empty list must not request another reset.
func isHashingPolicyExplicitlyCleared(d *schema.ResourceData) bool {
	rules, isConfigured := configuredHashingPolicy(d)
	if !isConfigured || len(rules) > 0 {
		return false
	}

	previousRules, _ := d.GetChange("hashing_policy")
	return len(previousRules.([]interface{})) > 0
}
