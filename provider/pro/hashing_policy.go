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

// configuredHashingPolicy reads configuration because an omitted or null policy
// can still have nonempty computed rules in state. Unknown rules are unavailable
// until Terraform resolves them during apply.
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
