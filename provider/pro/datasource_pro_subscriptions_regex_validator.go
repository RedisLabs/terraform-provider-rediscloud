package pro

import (
	"context"
	"fmt"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

var _ validator.String = validSubscriptionNameRegexValidator{}

type validSubscriptionNameRegexValidator struct{}

func (v validSubscriptionNameRegexValidator) Description(_ context.Context) string {
	return "value must be a valid Go regular expression"
}

func (v validSubscriptionNameRegexValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v validSubscriptionNameRegexValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() || req.ConfigValue.ValueString() == "" {
		return
	}

	if _, err := regexp.Compile(req.ConfigValue.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid subscription name regular expression",
			fmt.Sprintf("The value must be a valid Go regular expression: %s", err),
		)
	}
}
