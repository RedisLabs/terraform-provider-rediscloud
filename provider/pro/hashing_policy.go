package pro

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// These ordered rules are the Redis Cloud API's built-in Standard hashing policy.
const (
	defaultRegexRuleWithTag   = `.*\{(?<tag>.*)\}.*`
	defaultRegexRuleEntireKey = `(?<tag>.*)`
)

func isDefaultRegexRules(rules []string) bool {
	return len(rules) == 2 && rules[0] == defaultRegexRuleWithTag && rules[1] == defaultRegexRuleEntireKey
}

// Cached rules must never be sent on an unrelated update: rewriting them can flush the database.
func plannedHashingRules(ctx context.Context, config tfsdk.Config, plan types.List, prior *ProDatabaseModel) ([]string, diag.Diagnostics) {
	if len(plan.Elements()) == 0 || (prior != nil && plan.Equal(prior.HashingPolicy)) {
		return nil, nil
	}
	var configured types.List
	diags := config.GetAttribute(ctx, path.Root("hashing_policy"), &configured)
	if diags.HasError() || len(configured.Elements()) == 0 {
		return nil, diags
	}
	for _, rule := range configured.Elements() {
		if rule.IsUnknown() {
			return nil, diags
		}
	}
	// The plan incorporates lifecycle.ignore_changes, including individual rules.
	return stringList(ctx, plan)
}
