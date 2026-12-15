package customplanmodifiers

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
)

type UseStateIfEqualFold struct{}

func (UseStateIfEqualFold) Description(context.Context) string {
	return "Preserves the previous spelling when only the letter case changes."
}

func (m UseStateIfEqualFold) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (UseStateIfEqualFold) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.PlanValue.IsNull() || req.PlanValue.IsUnknown() || req.StateValue.IsNull() || req.StateValue.IsUnknown() {
		return
	}
	if strings.EqualFold(req.PlanValue.ValueString(), req.StateValue.ValueString()) {
		resp.PlanValue = req.StateValue
	}
}
