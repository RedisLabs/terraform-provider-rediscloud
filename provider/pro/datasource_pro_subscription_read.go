package pro

import (
	"context"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/RedisLabs/rediscloud-go-api/service/subscriptions"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/customtypes"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/utils"
)

// Read refreshes the Terraform state with the latest data.
func (d *proSubscriptionDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config ProSubscriptionDataSourceModel
	diags := req.Config.Get(ctx, &config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	var filters []utils.SubscriptionFilter
	if !config.Name.IsNull() && config.Name.ValueString() != "" {
		filters = append(filters, utils.SubscriptionNameFilter(config.Name.ValueString()))
	}

	subs, diags := listProSubscriptions(ctx, d.client, filters...)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	if len(subs) == 0 {
		resp.Diagnostics.AddError(
			"No Pro Subscriptions Found",
			"Your query returned no results. Please change your search criteria and try again.",
		)
		return
	}

	if len(subs) > 1 {
		resp.Diagnostics.AddError(
			"Multiple Pro Subscriptions Found",
			"Your query returned more than one result. Please change try a more specific search criteria and try again.",
		)
		return
	}

	model, diags := mapProSubscriptionWithBlocks(ctx, d.client, subs[0])
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	diags = resp.State.Set(ctx, &model)
	resp.Diagnostics.Append(diags...)
}

// mapProSubscriptionWithBlocks builds the full singular data-source model for a pro subscription:
// the basic subscription fields plus maintenance windows and pricing
func mapProSubscriptionWithBlocks(ctx context.Context, api *client.ApiClient, sub *subscriptions.Subscription) (ProSubscriptionDataSourceModel, diag.Diagnostics) {
	mappedSub, diags := mapProSubscription(ctx, sub)
	model := ProSubscriptionDataSourceModel{ProSubscriptionModel: mappedSub}
	if diags.HasError() {
		return model, diags
	}

	subId := redis.IntValue(sub.ID)

	m, err := api.Client.Maintenance.Get(ctx, subId)
	if err != nil {
		diags.AddError(
			"Unable to Read Subscription Maintenance Windows",
			err.Error(),
		)
		return model, diags
	}
	maintenanceWindows, d := customtypes.NewMaintenanceList(ctx, m)
	diags.Append(d...)
	if diags.HasError() {
		return model, diags
	}
	model.MaintenanceWindows = maintenanceWindows

	pricingList, err := api.Client.Pricing.List(ctx, subId)
	if err != nil {
		diags.AddError(
			"Unable to Read Subscription Pricing",
			err.Error(),
		)
		return model, diags
	}
	pricing, d := utils.PricingFromAPI(ctx, pricingList)
	diags.Append(d...)
	if diags.HasError() {
		return model, diags
	}
	model.Pricing = pricing

	return model, diags
}
