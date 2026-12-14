package pro

import (
	"testing"

	"github.com/RedisLabs/rediscloud-go-api/service/databases"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestIsDefaultRegexRules(t *testing.T) {
	testCases := []struct {
		name     string
		rules    []string
		expected bool
	}{
		{name: "nil rules"},
		{name: "empty rules", rules: []string{}},
		{
			name:     "canonical pair",
			rules:    []string{`.*\{(?<tag>.*)\}.*`, `(?<tag>.*)`},
			expected: true,
		},
		{
			name:  "reversed pair",
			rules: []string{`(?<tag>.*)`, `.*\{(?<tag>.*)\}.*`},
		},
		{name: "incomplete pair", rules: []string{`(?<tag>.*)`}},
		{
			name:  "additional custom rule",
			rules: []string{`^order:(?<tag>[0-9]+):.*$`, `.*\{(?<tag>.*)\}.*`, `(?<tag>.*)`},
		},
		{
			name:  "custom pair",
			rules: []string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`},
		},
	}
	for _, test := range testCases {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, test.expected, isDefaultRegexRules(test.rules))
		})
	}
}

func TestPlannedHashingRules(t *testing.T) {
	ctx := t.Context()
	schema := databaseSchema(t)
	custom, diags := types.ListValueFrom(ctx, types.StringType, []string{"one", "two"})
	require.False(t, diags.HasError(), diags)
	partial, diags := types.ListValue(types.StringType, []attr.Value{types.StringValue("one"), types.StringUnknown()})
	require.False(t, diags.HasError(), diags)
	empty, diags := types.ListValue(types.StringType, nil)
	require.False(t, diags.HasError(), diags)
	prior := &ProDatabaseModel{HashingPolicy: custom}
	for _, test := range []struct {
		name         string
		config, plan types.List
		prior        *ProDatabaseModel
		rules        []string
	}{
		{"omit cached policy", types.ListNull(types.StringType), custom, nil, nil},
		{"empty config", empty, custom, nil, nil},
		{"unknown config", types.ListUnknown(types.StringType), custom, nil, nil},
		{"unknown rule in config", partial, custom, nil, nil},
		{"unchanged policy", custom, custom, prior, nil},
		{"new policy", custom, custom, nil, []string{"one", "two"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			model := ProDatabaseTestModel()
			model.HashingPolicy = test.config
			config := tfsdk.Config{Schema: schema, Raw: mustPlan(t, schema, model).Raw}
			rules, diags := plannedHashingRules(ctx, config, test.plan, test.prior)
			require.False(t, diags.HasError(), diags)
			require.Equal(t, test.rules, rules)
		})
	}
}

func TestFlattenRegexRules(t *testing.T) {
	testCases := []struct {
		name               string
		rules              []*databases.RegexRule
		keepIfDefaultRules bool
		expected           []string
	}{
		{name: "no rules", expected: []string{}},
		{
			name: "implicit Standard policy",
			rules: []*databases.RegexRule{
				{Ordinal: 0, Pattern: `.*\{(?<tag>.*)\}.*`},
				{Ordinal: 1, Pattern: `(?<tag>.*)`},
			},
			expected: []string{},
		},
		{
			name: "explicit Standard policy",
			rules: []*databases.RegexRule{
				{Ordinal: 1, Pattern: `(?<tag>.*)`},
				{Ordinal: 0, Pattern: `.*\{(?<tag>.*)\}.*`},
			},
			keepIfDefaultRules: true,
			expected:           []string{`.*\{(?<tag>.*)\}.*`, `(?<tag>.*)`},
		},
		{
			name: "custom rules retained when flag is false",
			rules: []*databases.RegexRule{
				{Ordinal: 1, Pattern: `(?<tag>.*)`},
				{Ordinal: 0, Pattern: `^order:(?<tag>[0-9]+):.*$`},
			},
			expected: []string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`},
		},
		{
			name: "custom rules retained when flag is true",
			rules: []*databases.RegexRule{
				{Ordinal: 0, Pattern: `^order:(?<tag>[0-9]+):.*$`},
				{Ordinal: 1, Pattern: `(?<tag>.*)`},
			},
			keepIfDefaultRules: true,
			expected:           []string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`},
		},
	}
	for _, test := range testCases {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, test.expected, flattenRegexRules(test.rules, test.keepIfDefaultRules))
		})
	}
}
