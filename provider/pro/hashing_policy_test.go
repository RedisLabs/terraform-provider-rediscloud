package pro

import (
	"strconv"
	"testing"

	"github.com/RedisLabs/rediscloud-go-api/service/databases"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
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

func TestConfiguredHashingPolicy(t *testing.T) {
	policyType := cty.List(cty.String)
	configType := cty.Object(map[string]cty.Type{"hashing_policy": policyType})
	res := &schema.Resource{Schema: map[string]*schema.Schema{
		"hashing_policy": {
			Type: schema.TypeList, Optional: true, Computed: true,
			Elem: &schema.Schema{Type: schema.TypeString},
		},
	}}
	testCases := []struct {
		name               string
		config             cty.Value
		expectedRules      []string
		expectedConfigured bool
	}{
		{name: "configuration unavailable", config: cty.NullVal(configType)},
		{name: "configuration unknown", config: cty.UnknownVal(configType)},
		{
			name:   "omitted or null policy",
			config: cty.ObjectVal(map[string]cty.Value{"hashing_policy": cty.NullVal(policyType)}),
		},
		{
			name:   "unknown policy",
			config: cty.ObjectVal(map[string]cty.Value{"hashing_policy": cty.UnknownVal(policyType)}),
		},
		{
			name: "unknown rule",
			config: cty.ObjectVal(map[string]cty.Value{"hashing_policy": cty.ListVal([]cty.Value{
				cty.StringVal(`^order:(?<tag>[0-9]+):.*$`), cty.UnknownVal(cty.String),
			})}),
		},
		{
			name:               "explicit empty policy",
			config:             cty.ObjectVal(map[string]cty.Value{"hashing_policy": cty.ListValEmpty(cty.String)}),
			expectedRules:      []string{},
			expectedConfigured: true,
		},
		{
			name: "configured rule order",
			config: cty.ObjectVal(map[string]cty.Value{"hashing_policy": cty.ListVal([]cty.Value{
				cty.StringVal(`^order:(?<tag>[0-9]+):.*$`), cty.StringVal(`(?<tag>.*)`),
			})}),
			expectedRules:      []string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`},
			expectedConfigured: true,
		},
	}
	for _, test := range testCases {
		t.Run(test.name, func(t *testing.T) {
			data := res.Data(&terraform.InstanceState{RawConfig: test.config})
			rules, isConfigured := configuredHashingPolicy(data)
			require.Equal(t, test.expectedConfigured, isConfigured)
			require.Equal(t, test.expectedRules, rules)
		})
	}
}

func TestIsHashingPolicyExplicitlyCleared(t *testing.T) {
	policyType := cty.List(cty.String)
	res := &schema.Resource{Schema: map[string]*schema.Schema{
		"hashing_policy": {
			Type: schema.TypeList, Optional: true, Computed: true,
			Elem: &schema.Schema{Type: schema.TypeString},
		},
	}}
	testCases := []struct {
		name          string
		previousRules []string
		policy        cty.Value
		expected      bool
	}{
		{
			name:          "explicit empty list clears custom rules",
			previousRules: []string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`},
			policy:        cty.ListValEmpty(cty.String),
			expected:      true,
		},
		{
			name:          "explicit empty list clears an explicit built-in pair",
			previousRules: []string{`.*\{(?<tag>.*)\}.*`, `(?<tag>.*)`},
			policy:        cty.ListValEmpty(cty.String),
			expected:      true,
		},
		{
			name:          "already-empty policy does not reset again",
			previousRules: []string{},
			policy:        cty.ListValEmpty(cty.String),
		},
		{
			name:   "empty list without a previous policy does not reset",
			policy: cty.ListValEmpty(cty.String),
		},
		{
			name:          "omitted or null policy preserves previous rules",
			previousRules: []string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`},
			policy:        cty.NullVal(policyType),
		},
		{
			name:          "unknown policy does not request a reset",
			previousRules: []string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`},
			policy:        cty.UnknownVal(policyType),
		},
		{
			name:          "nonempty policy does not request a reset",
			previousRules: []string{`^order:(?<tag>[0-9]+):.*$`, `(?<tag>.*)`},
			policy:        cty.ListVal([]cty.Value{cty.StringVal(`^user:(?<tag>[0-9]+):.*$`), cty.StringVal(`(?<tag>.*)`)}),
		},
	}
	for _, test := range testCases {
		t.Run(test.name, func(t *testing.T) {
			attributes := map[string]string{}
			if test.previousRules != nil {
				attributes["hashing_policy.#"] = strconv.Itoa(len(test.previousRules))
				for i, rule := range test.previousRules {
					attributes["hashing_policy."+strconv.Itoa(i)] = rule
				}
			}
			data := res.Data(&terraform.InstanceState{
				Attributes: attributes,
				RawConfig:  cty.ObjectVal(map[string]cty.Value{"hashing_policy": test.policy}),
			})
			require.Equal(t, test.expected, isHashingPolicyExplicitlyCleared(data))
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
