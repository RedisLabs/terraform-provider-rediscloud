package iris

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type AgentMemoryTypeModel struct {
	Timeouts          timeouts.Value      `tfsdk:"timeouts"`
	Description       types.String        `tfsdk:"description"`
	ExtractionPrompt  types.String        `tfsdk:"extraction_prompt"`
	ExtractionEnabled types.Bool          `tfsdk:"extraction_enabled"`
	Fields            MemoryFieldSetValue `tfsdk:"field"`
	ID                types.String        `tfsdk:"id"`
	Name              types.String        `tfsdk:"name"`
	Revision          types.String        `tfsdk:"revision"`
	StoreID           types.String        `tfsdk:"store_id"`
}

func (m *AgentMemoryTypeModel) setFromAPI(ctx context.Context, current *agentMemoryTypeResponse) diag.Diagnostics {
	var diagnostics diag.Diagnostics
	m.Description = types.StringPointerValue(current.Description)
	if current.ExtractionStrategy != nil {
		m.ExtractionPrompt = types.StringPointerValue(current.ExtractionStrategy.Prompt)
		m.ExtractionEnabled = types.BoolPointerValue(current.ExtractionStrategy.Enabled)
	} else {
		m.ExtractionPrompt = types.StringNull()
		m.ExtractionEnabled = types.BoolNull()
	}
	v, d := memoryFieldsFromAPI(ctx, current.Fields)
	diagnostics.Append(d...)
	m.Fields = v
	if current.Name != nil {
		m.Name = types.StringPointerValue(current.Name)
	}
	m.Revision = types.StringPointerValue(current.Revision)
	m.ID = types.StringValue(m.StoreID.ValueString() + "/" + m.Name.ValueString())
	return diagnostics
}
