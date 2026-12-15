package pro

import (
	"context"
	"net/url"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

type redisURLValidator struct{}

func (v redisURLValidator) Description(context.Context) string {
	return "value must be a redis:// URL"
}

func (v redisURLValidator) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (v redisURLValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	parsed, err := url.Parse(req.ConfigValue.ValueString())
	if err != nil || parsed.Scheme != "redis" || parsed.Host == "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid replica URI", "Value must be a redis:// URL with a host.")
	}
}
