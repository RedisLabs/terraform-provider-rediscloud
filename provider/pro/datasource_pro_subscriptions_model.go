package pro

import (
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ProSubscriptionsDataSourceModel describes the list data source data model. Each element
// is only a subset of the singular data source model, without maintenance_windows and
// pricing, because both of those require additional API calls per subscription.
type ProSubscriptionsDataSourceModel struct {
	Filters       []proSubscriptionsFiltersModel `tfsdk:"filters"`
	Subscriptions []ProSubscriptionModel         `tfsdk:"subscriptions"`
}

type proSubscriptionsFiltersModel struct {
	Name        types.String `tfsdk:"name"`
	NamePattern types.String `tfsdk:"name_pattern"`
}
