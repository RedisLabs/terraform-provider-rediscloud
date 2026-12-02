package iris

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
)

func (r *identityAPIKeyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data, config IdentityAPIKeyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	ctx, cancel := operationContext(ctx, data.Timeouts.Create, defaultOperationTimeout, &resp.Diagnostics)
	defer cancel()
	if resp.Diagnostics.HasError() {
		return
	}

	grants, grantDiags := grantsToAPI(ctx, config.Grants, optionalString(config.Tenant))
	resp.Diagnostics.Append(grantDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := identityAPIKeyCreateRequest{
		ExpiresAt: optionalInt64(data.ExpiresAt),
		Grants:    grants,
		Name:      optionalString(config.Name),
		UserID:    optionalString(config.UserID),
	}
	var created identityAPIKeyResponse
	if err := r.client.Do(ctx, http.MethodPost, "/v1/api-keys", nil, body, &created); err != nil {
		resp.Diagnostics.AddError("Failed to create Iris resource", err.Error())
		return
	}
	if created.KeyID == nil || *created.KeyID == "" {
		resp.Diagnostics.AddError("Missing Iris resource identifier", "The resource may have been created, but the response omitted its identifier. Inspect the service before retrying.")
		return
	}
	data.ID = types.StringPointerValue(created.KeyID)
	data.Token = types.StringPointerValue(created.Token)
	data.CreatedAt = types.Int64PointerValue(created.CreatedAt)
	resp.Diagnostics.Append(r.refresh(ctx, &resp.State, &data, "created")...)
}

func (r *identityAPIKeyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data IdentityAPIKeyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	ctx, cancel := operationContext(ctx, data.Timeouts.Read, defaultReadTimeout, &resp.Diagnostics)
	defer cancel()
	if resp.Diagnostics.HasError() {
		return
	}

	current, err := r.read(ctx, &data)
	if client.IrisNotFound(err) {
		// Iris also deletes a key when it expires, so the key may not have been deleted by anyone.
		removeMissingFromState(ctx, resp, "Iris API key not found",
			"The API key "+strconv.Quote(data.ID.ValueString()),
			"It was deleted or it expired, because Iris deletes expired keys. The next plan creates a new key with a new token that its consumers must switch to. If `expires_at` is a fixed timestamp that has passed, set a future one first, because Iris rejects a past expiry at creation.")
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Failed to read Iris resource", err.Error())
		return
	}
	resp.Diagnostics.Append(data.setFromAPI(ctx, current)...)
	resp.Diagnostics.Append(saveState(ctx, &resp.State, &data)...)
}

func (r *identityAPIKeyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data, config IdentityAPIKeyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	var previous IdentityAPIKeyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &previous)...)
	ctx, cancel := operationContext(ctx, data.Timeouts.Update, defaultOperationTimeout, &resp.Diagnostics)
	defer cancel()
	if resp.Diagnostics.HasError() {
		return
	}

	var grants []identityGrant
	if !data.Grants.Equal(previous.Grants) {
		current, err := r.read(ctx, &previous)
		if err != nil {
			resp.Diagnostics.AddError("Unable to verify existing grant policy", err.Error())
			return
		}
		if current.Grants == nil {
			resp.Diagnostics.AddError("Unable to verify existing grant policy", "The read response omitted grants; no policy update was sent.")
			return
		}
		if hasGrantConstraints(*current.Grants) {
			resp.Diagnostics.AddError("Cannot overwrite constrained grants", "This key has service-managed constraints that Terraform cannot represent. Metadata updates and deletion are allowed, but grant changes must be made through the owning service.")
			return
		}

		var d diag.Diagnostics
		// A tenant change replaces the key, so an update always keeps the stored tenant.
		grants, d = grantsToAPI(ctx, data.Grants, optionalString(previous.Tenant))
		resp.Diagnostics.Append(d...)
	}
	if resp.Diagnostics.HasError() {
		return
	}
	body := identityAPIKeyUpdateRequest{
		ExpiresAt: changedInt64(data.ExpiresAt, previous.ExpiresAt),
		Grants:    grants,
		Name:      changedString(config.Name, previous.Name),
	}
	if body.Name == nil && body.ExpiresAt == nil && body.Grants == nil {
		previous.Timeouts = data.Timeouts
		resp.Diagnostics.Append(saveState(ctx, &resp.State, &previous)...)
		return
	}
	if err := r.client.Do(ctx, "PATCH", "/v1/api-keys/"+escaped(data.ID), nil, body, nil); err != nil {
		resp.Diagnostics.AddError("Failed to update Iris resource", err.Error())
		return
	}
	resp.Diagnostics.Append(r.refresh(ctx, &resp.State, &data, "updated")...)
}

func (r *identityAPIKeyResource) refresh(ctx context.Context, state *tfsdk.State, data *IdentityAPIKeyModel, action string) diag.Diagnostics {
	return readAfterWrite(ctx, state, data, action, false,
		func() (*identityAPIKeyResponse, error) { return r.read(ctx, data) },
		func(current *identityAPIKeyResponse) diag.Diagnostics { return data.setFromAPI(ctx, current) })
}

func (r *identityAPIKeyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data IdentityAPIKeyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	ctx, cancel := operationContext(ctx, data.Timeouts.Delete, defaultOperationTimeout, &resp.Diagnostics)
	defer cancel()
	if resp.Diagnostics.HasError() {
		return
	}

	query := url.Values{}
	if err := r.client.Do(ctx, http.MethodDelete, "/v1/api-keys/"+escaped(data.ID), query, nil, nil); err != nil && !client.IrisNotFound(err) {
		resp.Diagnostics.AddError("Failed to delete Iris resource", err.Error())
	}
}

func (r *identityAPIKeyResource) read(ctx context.Context, data *IdentityAPIKeyModel) (*identityAPIKeyResponse, error) {
	var current identityAPIKeyResponse
	if err := r.client.Do(ctx, http.MethodGet, "/v1/api-keys/"+escaped(data.ID), nil, nil, &current); err != nil {
		return nil, err
	}
	if err := verifyID(data.ID, current.KeyID); err != nil {
		return nil, err
	}
	return &current, nil
}
