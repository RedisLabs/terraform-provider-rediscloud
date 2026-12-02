package iris

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type IdentityAPIKeyModel struct {
	Timeouts  timeouts.Value `tfsdk:"timeouts"`
	CreatedAt types.Int64    `tfsdk:"created_at"`
	ExpiresAt types.Int64    `tfsdk:"expires_at"`
	Grants    types.Set      `tfsdk:"grant"`
	ID        types.String   `tfsdk:"id"`
	Name      types.String   `tfsdk:"name"`
	Tenant    types.String   `tfsdk:"tenant"`
	Token     types.String   `tfsdk:"token"`
	UserID    types.String   `tfsdk:"user_id"`
}

func (m *IdentityAPIKeyModel) setFromAPI(ctx context.Context, current *identityAPIKeyResponse) diag.Diagnostics {
	var diagnostics diag.Diagnostics
	m.CreatedAt = types.Int64PointerValue(current.CreatedAt)
	if current.ExpiresAt != nil {
		m.ExpiresAt = types.Int64PointerValue(current.ExpiresAt)
	} else {
		m.ExpiresAt = types.Int64Value(0)
	}
	if current.KeyID != nil {
		m.ID = types.StringPointerValue(current.KeyID)
	}
	m.Name = types.StringPointerValue(current.Name)
	m.Tenant = types.StringPointerValue(current.TenantID)
	m.UserID = types.StringPointerValue(current.UserID)
	var remote []identityGrantResponse
	if current.Grants != nil {
		remote = *current.Grants
	}
	grants, d := grantsFromAPI(ctx, remote)
	diagnostics.Append(d...)
	if !diagnostics.HasError() {
		m.Grants = grants
	}
	return diagnostics
}
