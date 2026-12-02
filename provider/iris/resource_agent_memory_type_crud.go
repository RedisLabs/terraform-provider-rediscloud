package iris

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
)

func (r *agentMemoryTypeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data, config AgentMemoryTypeModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	ctx, cancel := operationContext(ctx, data.Timeouts.Create, defaultOperationTimeout, &resp.Diagnostics)
	defer cancel()
	if resp.Diagnostics.HasError() {
		return
	}

	fields, d := memoryFieldsToAPI(ctx, config.Fields)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := agentMemoryTypeCreateRequest{
		Description:        optionalString(config.Description),
		ExtractionStrategy: extractionToAPI(config.ExtractionPrompt, config.ExtractionEnabled),
		Fields:             fields,
		Name:               optionalString(config.Name),
	}
	unlock, err := lockMemoryTypes(ctx, data.StoreID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to lock memory types", err.Error())
		return
	}
	defer unlock()
	created, err := createAgentMemoryType(ctx, r.client, data.StoreID, body)
	if err != nil {
		resp.Diagnostics.AddError("Failed to create Iris resource", err.Error()+memoryTypeConflictAdvice(err))
		return
	}
	if created.Name == nil || *created.Name == "" {
		resp.Diagnostics.AddError("Missing Iris resource identifier", "The resource may have been created, but the response omitted its identifier. Inspect the service before retrying.")
		return
	}
	resp.Diagnostics.Append(data.setFromAPI(ctx, created)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// A failed create would taint the type, and replacing it permanently retires its name.
	resp.Diagnostics.Append(r.refresh(ctx, &resp.State, &data, "created", true)...)
}

func (r *agentMemoryTypeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data AgentMemoryTypeModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	ctx, cancel := operationContext(ctx, data.Timeouts.Read, defaultReadTimeout, &resp.Diagnostics)
	defer cancel()
	if resp.Diagnostics.HasError() {
		return
	}

	current, err := r.read(ctx, &data)
	if client.IrisNotFound(err) {
		removeMissingFromState(ctx, resp, "Iris memory type not found",
			fmt.Sprintf("The memory type %q in store %q", data.Name.ValueString(), data.StoreID.ValueString()),
			"If the whole store was deleted, the next plan creates both again. If only the type was deleted, Iris permanently retires its name in that store, so creating it again fails; configure a new name.")
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Failed to read Iris resource", err.Error())
		return
	}
	resp.Diagnostics.Append(data.setFromAPI(ctx, current)...)
	resp.Diagnostics.Append(saveState(ctx, &resp.State, &data)...)
}

func (r *agentMemoryTypeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data AgentMemoryTypeModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	var previous AgentMemoryTypeModel
	resp.Diagnostics.Append(req.State.Get(ctx, &previous)...)
	ctx, cancel := operationContext(ctx, data.Timeouts.Update, defaultOperationTimeout, &resp.Diagnostics)
	defer cancel()
	if resp.Diagnostics.HasError() {
		return
	}

	if !data.Description.Equal(previous.Description) || !data.Fields.Equal(previous.Fields) {
		resp.Diagnostics.AddError("Immutable memory type", "Description and fields cannot be updated. Use a new type name rather than deleting and recreating a retired name.")
		return
	}
	if data.Revision.IsUnknown() {
		data.Revision = previous.Revision
	}
	body := agentMemoryTypeUpdateRequest{
		ExtractionStrategy: &memoryExtraction{Prompt: changedString(data.ExtractionPrompt, previous.ExtractionPrompt), Enabled: changedBool(data.ExtractionEnabled, previous.ExtractionEnabled)},
		ExpectedRevision:   previous.Revision.ValueString(),
	}
	if body.ExtractionStrategy.Prompt == nil && body.ExtractionStrategy.Enabled == nil {
		previous.Timeouts = data.Timeouts
		resp.Diagnostics.Append(saveState(ctx, &resp.State, &previous)...)
		return
	}
	unlock, err := lockMemoryTypes(ctx, data.StoreID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to lock memory types", err.Error())
		return
	}
	defer unlock()
	if err := updateAgentMemoryType(ctx, r.client, data.StoreID, data.Name, body, nil); err != nil {
		resp.Diagnostics.AddError("Failed to update Iris resource", err.Error())
		return
	}
	resp.Diagnostics.Append(r.refresh(ctx, &resp.State, &data, "updated", false)...)
}

func (r *agentMemoryTypeResource) refresh(ctx context.Context, state *tfsdk.State, data *AgentMemoryTypeModel, action string, warnOnly bool) diag.Diagnostics {
	return readAfterWrite(ctx, state, data, action, warnOnly,
		func() (*agentMemoryTypeResponse, error) { return r.read(ctx, data) },
		func(current *agentMemoryTypeResponse) diag.Diagnostics { return data.setFromAPI(ctx, current) })
}

func (r *agentMemoryTypeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data AgentMemoryTypeModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	ctx, cancel := operationContext(ctx, data.Timeouts.Delete, defaultOperationTimeout, &resp.Diagnostics)
	defer cancel()
	if resp.Diagnostics.HasError() {
		return
	}

	unlock, err := lockMemoryTypes(ctx, data.StoreID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to lock memory types", err.Error())
		return
	}
	defer unlock()
	current, err := r.read(ctx, &data)
	if client.IrisNotFound(err) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Failed to read memory type before deletion", err.Error())
		return
	}
	if current.Revision == nil || *current.Revision == "" {
		resp.Diagnostics.AddError("Missing Iris revision", "The service omitted the current memory-type revision; no deletion was sent.")
		return
	}
	if memoryTypeExtractionEnabled(current) {
		disabled := false
		body := agentMemoryTypeUpdateRequest{ExpectedRevision: *current.Revision, ExtractionStrategy: &memoryExtraction{Enabled: &disabled}}
		var updated agentMemoryTypeResponse
		err = updateAgentMemoryType(ctx, r.client, data.StoreID, data.Name, body, &updated)
		if client.IrisNotFound(err) {
			return
		}
		if err != nil {
			resp.Diagnostics.AddError("Failed to disable memory-type extraction before deletion", err.Error())
			return
		}
		// Disabling increments the revision. Read it back rather than guessing a token.
		current, err = r.read(ctx, &data)
		if client.IrisNotFound(err) {
			return
		}
		if err != nil {
			resp.Diagnostics.AddError("Failed to read disabled memory type", err.Error())
			return
		}
		if memoryTypeExtractionEnabled(current) {
			resp.Diagnostics.AddError("Memory-type extraction is still enabled", "The service did not confirm that extraction was disabled; no deletion was sent.")
			return
		}
	}
	if current.Revision == nil || *current.Revision == "" {
		resp.Diagnostics.AddError("Missing Iris revision", "The service omitted the current memory-type revision; no deletion was sent.")
		return
	}
	if err := deleteAgentMemoryType(ctx, r.client, data.StoreID, data.Name, *current.Revision); err != nil && !client.IrisNotFound(err) {
		resp.Diagnostics.AddError("Failed to delete Iris resource", err.Error())
	}

}

func (r *agentMemoryTypeResource) read(ctx context.Context, data *AgentMemoryTypeModel) (*agentMemoryTypeResponse, error) {
	return getAgentMemoryType(ctx, r.client, data.StoreID, data.Name)
}

// memoryTypeConflictAdvice explains a create that Iris refused with a conflict. The
// client keeps a problem's detail only for validation errors, so the error alone
// says "409 Conflict" and not why. Within a store a name conflicts when a type of
// that name exists or when an earlier deletion retired it, and Iris never reuses a
// removed name. Terraform deletes a type before it creates the replacement, so
// replacing a type under the same name takes the second path.
func memoryTypeConflictAdvice(err error) string {
	var response *client.IrisHTTPError
	if !errors.As(err, &response) || response.StatusCode != http.StatusConflict {
		return ""
	}
	return "\n\nWithin a store, a memory type name conflicts when a type with that name already exists or when an earlier deletion retired it: Iris never reuses a removed name, including case variants. Terraform deletes a type before it creates its replacement, so replacing a type under the same name (for example with `terraform apply -replace` or after `terraform taint`) fails this way and leaves the type deleted. Use a different name."
}

func memoryTypeExtractionEnabled(current *agentMemoryTypeResponse) bool {
	strategy := current.ExtractionStrategy
	return strategy != nil && (strategy.Enabled == nil || *strategy.Enabled)
}

// The service updates one shared registry for every type in a store, so a
// capacity-one channel per store serialises each complete operation (including
// disable/read/delete) and lets a queued waiter give up when its deadline passes.
// A provider process is short-lived, so the map is deliberately never pruned.
var memoryTypeLocks sync.Map

func lockMemoryTypes(ctx context.Context, storeID string) (func(), error) {
	gate, _ := memoryTypeLocks.LoadOrStore(storeID, make(chan struct{}, 1))
	lock := gate.(chan struct{})
	select {
	case lock <- struct{}{}:
		return func() { <-lock }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
