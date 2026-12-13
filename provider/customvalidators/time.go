package customvalidators

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

type Time struct{}

func (v Time) Description(context.Context) string {
	return "value must be a valid time in HH:MM format (24-hour)"
}

func (v Time) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v Time) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() || req.ConfigValue.ValueString() == "" {
		return
	}
	if _, err := time.Parse("15:04", req.ConfigValue.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid time format", fmt.Sprintf("Value must be a valid time in HH:MM format (24-hour), got: %q", req.ConfigValue.ValueString()))
	}
}
