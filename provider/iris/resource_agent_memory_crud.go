package iris

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"syscall"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
)

func (r *agentMemoryResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data, config AgentMemoryModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	ctx, cancel := operationContext(ctx, data.Timeouts.Create, defaultOperationTimeout, &resp.Diagnostics)
	defer cancel()
	if resp.Diagnostics.HasError() {
		return
	}

	data.BuiltInDetectors = config.BuiltInDetectors
	data.CustomDetectors = config.CustomDetectors
	settings, d := data.apiPatch(ctx, config, AgentMemoryModel{})
	resp.Diagnostics.Append(d...)
	customTypes, d := memoryTypesToAPI(ctx, config.CustomMemoryTypes)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}
	body := agentMemoryCreateRequest{Database: memoryDatabase{DatabaseID: config.DatabaseID.ValueString()}, CustomMemoryTypes: customTypes, ExtractionStrategy: optionalString(config.ExtractionStrategy), agentMemorySettings: settings}
	created, err := createAgentMemoryStore(ctx, r.client, body)
	if err != nil {
		resp.Diagnostics.AddError("Failed to create Iris resource", err.Error())
		return
	}
	if created.StoreID == nil || *created.StoreID == "" {
		resp.Diagnostics.AddError("Missing Iris resource identifier", "The resource may have been created, but the response omitted its identifier. Inspect the service before retrying.")
		return
	}
	data.ID = types.StringPointerValue(created.StoreID)
	data.State = types.StringPointerValue(created.State)
	resp.Diagnostics.Append(r.refresh(ctx, &resp.State, &data, "created")...)
}

func (r *agentMemoryResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data AgentMemoryModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	ctx, cancel := operationContext(ctx, data.Timeouts.Read, defaultReadTimeout, &resp.Diagnostics)
	defer cancel()
	if resp.Diagnostics.HasError() {
		return
	}

	current, err := r.read(ctx, &data, false)
	if client.IrisNotFound(err) {
		removeMissingFromState(ctx, resp, "Iris memory store not found",
			fmt.Sprintf("The store %q", data.ID.ValueString()),
			"The next plan creates a new store with a new ID. Terraform does not restore the deleted store's data, and anything outside Terraform that uses the old ID must switch to the new one.")
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Failed to read Iris resource", err.Error())
		return
	}
	resp.Diagnostics.Append(data.setFromAPI(ctx, current)...)
	resp.Diagnostics.Append(saveState(ctx, &resp.State, &data)...)
}

func (r *agentMemoryResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data, config AgentMemoryModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	var previous AgentMemoryModel
	resp.Diagnostics.Append(req.State.Get(ctx, &previous)...)
	ctx, cancel := operationContext(ctx, data.Timeouts.Update, defaultOperationTimeout, &resp.Diagnostics)
	defer cancel()
	if resp.Diagnostics.HasError() {
		return
	}

	data.BuiltInDetectors = config.BuiltInDetectors
	data.CustomDetectors = config.CustomDetectors
	body, d := data.apiPatch(ctx, config, previous)
	resp.Diagnostics.Append(d...)
	if resp.Diagnostics.HasError() {
		return
	}
	if body == (agentMemorySettings{}) {
		// Local preferences and releasing management of a secret require no API write.
		previous.FlushOnDelete = data.FlushOnDelete
		previous.Timeouts = data.Timeouts
		previous.LLMAPIKey = types.StringNull()
		previous.LLMAPIKeyVersion = data.LLMAPIKeyVersion
		previous.EmbeddingAPIKey = types.StringNull()
		previous.EmbeddingAPIKeyVersion = data.EmbeddingAPIKeyVersion
		previous.ClassificationAPIKey = types.StringNull()
		previous.ClassificationAPIKeyVersion = data.ClassificationAPIKeyVersion
		resp.Diagnostics.Append(saveState(ctx, &resp.State, &previous)...)
		return
	}
	if err := updateAgentMemoryStore(ctx, r.client, data.ID, body); err != nil {
		resp.Diagnostics.AddError("Failed to update Iris resource", err.Error())
		return
	}
	resp.Diagnostics.Append(r.refresh(ctx, &resp.State, &data, "updated")...)
}

func (r *agentMemoryResource) refresh(ctx context.Context, state *tfsdk.State, data *AgentMemoryModel, action string) diag.Diagnostics {
	return readAfterWrite(ctx, state, data, action, false,
		func() (*agentMemoryResponse, error) { return r.read(ctx, data, true) },
		func(current *agentMemoryResponse) diag.Diagnostics { return data.setFromAPI(ctx, current) })
}

func (r *agentMemoryResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data AgentMemoryModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	ctx, cancel := operationContext(ctx, data.Timeouts.Delete, defaultOperationTimeout, &resp.Diagnostics)
	defer cancel()
	if resp.Diagnostics.HasError() {
		return
	}

	if err := deleteAgentMemoryStore(ctx, r.client, data.ID, data.FlushOnDelete.ValueBool()); err != nil && !client.IrisNotFound(err) {
		resp.Diagnostics.AddError("Failed to delete Iris resource", err.Error())
	}
}

// readinessPollInterval is how often the readiness wait reads the store. It is a
// variable only so that tests need not wait out the real interval.
var readinessPollInterval = 5 * time.Second

// absentStoreGrace bounds how long the readiness wait keeps reading a store that
// Iris reports as not found. A read can briefly lag a create or an update, but a
// store that stays absent has been deleted, and waiting out the whole operation
// deadline (30 minutes by default) would only delay the error. Other transient
// failures are not bounded by it because they say nothing about the store.
var absentStoreGrace = 5 * time.Minute

func (r *agentMemoryResource) read(ctx context.Context, data *AgentMemoryModel, wait bool) (*agentMemoryResponse, error) {
	fetch := func(ctx context.Context) (*agentMemoryResponse, error) {
		return getAgentMemoryStore(ctx, r.client, data.ID)
	}
	if !wait {
		return fetch(ctx)
	}
	var last *agentMemoryResponse
	var mu sync.Mutex
	duration := defaultOperationTimeout
	if deadline, ok := ctx.Deadline(); ok {
		duration = time.Until(deadline)
	}
	waiter := retry.StateChangeConf{Pending: []string{"PROVISIONING"}, Target: []string{"READY"}, Timeout: duration, PollInterval: readinessPollInterval, NotFoundChecks: int(min(duration, absentStoreGrace)/readinessPollInterval) + 1, Refresh: func() (any, string, error) {
		attempt, cancel := context.WithTimeout(ctx, time.Minute)
		current, err := fetch(attempt)
		cancel()
		if err != nil {
			if ctx.Err() == nil && retryableStoreRead(err) {
				var response *client.IrisHTTPError
				if errors.As(err, &response) && response.RetryAfter > 0 {
					timer := time.NewTimer(response.RetryAfter)
					defer timer.Stop()
					select {
					case <-ctx.Done():
						return nil, "", ctx.Err()
					case <-timer.C:
					}
				}
				if client.IrisNotFound(err) {
					// The waiter counts a nil result as an absent store and gives up after
					// NotFoundChecks of them.
					return nil, "", nil
				}
				// Any other transient failure says nothing about the store. A non-nil
				// result keeps the wait pending without counting as absence, so only the
				// operation deadline ends it.
				return &agentMemoryResponse{}, "PROVISIONING", nil
			}
			return nil, "", err
		}
		mu.Lock()
		last = current
		mu.Unlock()
		state := ""
		if current.State != nil {
			state = *current.State
		}
		return current, state, nil
	}}
	_, err := waiter.WaitForStateContext(ctx)
	if absent := (*retry.NotFoundError)(nil); errors.As(err, &absent) {
		err = fmt.Errorf("the store was still not found in Iris after waiting %s for it to appear", min(duration, absentStoreGrace))
	}
	mu.Lock()
	defer mu.Unlock()
	return last, err
}

// Retry only reads during readiness; mutation errors remain visible to the caller.
func retryableStoreRead(err error) bool {
	var response *client.IrisHTTPError
	if errors.As(err, &response) {
		switch response.StatusCode {
		case 404, 408, 429, 500, 502, 503, 504, 520, 521, 522, 523, 524:
			return true
		}
		return false
	}
	// A body cut off or a connection closed mid-response says nothing about the
	// store, and the read is repeatable. Malformed JSON is deliberately not
	// listed: repeating the same read cannot fix it.
	if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) || errors.Is(err, syscall.ECONNRESET) {
		return true
	}
	var network net.Error
	return errors.As(err, &network) && network.Timeout()
}
