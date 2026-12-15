package customvalidators

import (
	"context"
	"fmt"
	"net"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

type CIDR struct{}

func (v CIDR) Description(context.Context) string { return "value must be a valid CIDR" }

func (v CIDR) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (v CIDR) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if _, _, err := net.ParseCIDR(req.ConfigValue.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid CIDR", fmt.Sprintf("Value must be a valid CIDR, got: %q", req.ConfigValue.ValueString()))
	}
}
