package pro

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/utils"
)

// Read refreshes the Terraform state with the latest data.
func (d *proSubscriptionsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config ProSubscriptionsDataSourceModel
	diags := req.Config.Get(ctx, &config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	filters, diags := proSubscriptionFiltersFromModel(config.Filters)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	subs, diags := listProSubscriptions(ctx, d.client, filters...)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// A non-null but possibly empty list: an account with no matching pro subscriptions
	// yields an empty subscriptions list rather than an error.
	subscriptionList := make([]ProSubscriptionModel, 0, len(subs))
	for _, sub := range subs {
		model, diags := mapProSubscription(ctx, sub)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
		subscriptionList = append(subscriptionList, model)
	}

	// Echo the config's filters back: it's an optional, non-computed input, so state must
	// match config.
	model := ProSubscriptionsDataSourceModel{
		Filters:       config.Filters,
		Subscriptions: subscriptionList,
	}

	diags = resp.State.Set(ctx, &model)
	resp.Diagnostics.Append(diags...)
}

// proSubscriptionFiltersFromModel converts the configured filter blocks into the
// filter passed to the subscription list. Each block is an OR alternative. Omitted
// blocks return no filter so the data source lists every Pro subscription.
func proSubscriptionFiltersFromModel(configuredFilters []proSubscriptionsFiltersModel) ([]utils.SubscriptionFilter, diag.Diagnostics) {
	filterAlternatives := make([]utils.SubscriptionFilter, 0, len(configuredFilters))
	for _, configuredFilter := range configuredFilters {
		if !configuredFilter.Name.IsNull() && !configuredFilter.Name.IsUnknown() {
			filterAlternatives = append(filterAlternatives, utils.SubscriptionNameFilter(configuredFilter.Name.ValueString()))
			continue
		}

		if !configuredFilter.NamePattern.IsNull() && !configuredFilter.NamePattern.IsUnknown() {
			pattern := configuredFilter.NamePattern.ValueString()
			filter, err := utils.SubscriptionNamePatternFilter(pattern)
			if err != nil {
				var diags diag.Diagnostics
				diags.AddError(
					"Invalid subscription name regular expression",
					fmt.Sprintf("The configured subscription name regular expression %q could not be compiled: %s", pattern, err),
				)
				return nil, diags
			}
			filterAlternatives = append(filterAlternatives, filter)
		}
	}

	if len(configuredFilters) == 0 {
		return nil, nil
	}

	return []utils.SubscriptionFilter{utils.AnySubscriptionFilter(filterAlternatives...)}, nil
}
