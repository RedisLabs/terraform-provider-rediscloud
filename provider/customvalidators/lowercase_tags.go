package customvalidators

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type LowercaseTags struct{}

func (v LowercaseTags) Description(context.Context) string {
	return "tag keys and values must be lower case"
}

func (v LowercaseTags) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v LowercaseTags) ValidateMap(_ context.Context, req validator.MapRequest, resp *validator.MapResponse) {
	var invalid []string
	for key, tag := range req.ConfigValue.Elements() {
		value := tag.(types.String).ValueString()
		if key != strings.ToLower(key) {
			invalid = append(invalid, key)
		}
		if value != strings.ToLower(value) {
			invalid = append(invalid, value)
		}
	}
	if len(invalid) > 0 {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid tags",
			fmt.Sprintf("tag keys and values must be lower case, invalid entries: %s", strings.Join(invalid, ", ")),
		)
	}
}
