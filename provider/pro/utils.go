package pro

import (
	"context"
	"strconv"
	"strings"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/RedisLabs/rediscloud-go-api/service/subscriptions"
	redisTags "github.com/RedisLabs/rediscloud-go-api/service/tags"
	"github.com/hashicorp/go-cty/cty"
	frameworkdiag "github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	"github.com/RedisLabs/terraform-provider-rediscloud/provider/client"
	"github.com/RedisLabs/terraform-provider-rediscloud/provider/utils"
)

// listProSubscriptions returns the account's Pro subscriptions in stable ID order,
// optionally narrowed by additional filters.
func listProSubscriptions(ctx context.Context, api *client.ApiClient, filters ...utils.SubscriptionFilter) ([]*subscriptions.Subscription, frameworkdiag.Diagnostics) {
	var diags frameworkdiag.Diagnostics

	if api == nil {
		diags.AddError(
			"Provider Not Configured",
			"The provider client is not configured. This is an internal error - please report this to the provider developers.",
		)
		return nil, diags
	}

	subs, err := api.Client.Subscription.List(ctx)
	if err != nil {
		diags.AddError(
			"Unable to Read Pro Subscriptions",
			err.Error(),
		)
		return nil, diags
	}

	proFilters := append([]utils.SubscriptionFilter{utils.ProSubscriptionFilter()}, filters...)

	return utils.FilterAndSortSubscriptions(subs, proFilters...), diags
}

// mapProSubscription maps the fields available directly from Subscription.List.
func mapProSubscription(ctx context.Context, sub *subscriptions.Subscription) (ProSubscriptionModel, frameworkdiag.Diagnostics) {
	var diags frameworkdiag.Diagnostics
	var model ProSubscriptionModel

	model.ID = types.StringValue(strconv.Itoa(redis.IntValue(sub.ID)))
	model.Name = types.StringValue(redis.StringValue(sub.Name))

	paymentMethodID := ""
	if sub.PaymentMethodID != nil {
		paymentMethodID = strconv.Itoa(redis.IntValue(sub.PaymentMethodID))
	}
	model.PaymentMethodID = types.StringValue(paymentMethodID)
	model.PaymentMethod = types.StringValue(redis.StringValue(sub.PaymentMethod))
	model.MemoryStorage = types.StringValue(redis.StringValue(sub.MemoryStorage))
	model.NumberOfDatabases = types.Int64Value(int64(redis.IntValue(sub.NumberOfDatabases)))
	model.Status = types.StringValue(redis.StringValue(sub.Status))
	model.PrometheusEndpoint = types.StringValue(redis.StringValue(sub.PrometheusEndpoint))

	cmkEnabled := sub.PersistentStorageEncryptionType != nil &&
		redis.StringValue(sub.PersistentStorageEncryptionType) == utils.CmkEnabledString
	model.CustomerManagedKeyEnabled = types.BoolValue(cmkEnabled)

	cmkServiceAccount := ""
	cmkAwsRoleArn := ""
	if sub.CustomerManagedKeyAccessDetails != nil {
		cmkServiceAccount = redis.StringValue(sub.CustomerManagedKeyAccessDetails.RedisServiceAccount)
		cmkAwsRoleArn = redis.StringValue(sub.CustomerManagedKeyAccessDetails.AwsRoleArn)
	}
	model.CustomerManagedKeyRedisServiceAccount = types.StringValue(cmkServiceAccount)
	model.CustomerManagedKeyAwsRoleArn = types.StringValue(cmkAwsRoleArn)

	model.CustomerManagedKeyDeletionGracePeriod = types.StringValue(redis.StringValue(sub.DeletionGracePeriod))

	// Public endpoint access defaults to enabled when the API omits the field.
	publicEndpointAccess := true
	if sub.PublicEndpointAccess != nil {
		publicEndpointAccess = redis.BoolValue(sub.PublicEndpointAccess)
	}
	model.PublicEndpointAccess = types.BoolValue(publicEndpointAccess)

	cloudProvider, d := utils.CloudProvidersFromAPI(ctx, sub.CloudDetails)
	diags.Append(d...)
	if diags.HasError() {
		return model, diags
	}
	model.CloudProvider = cloudProvider

	return model, diags
}

func ReadTags(ctx context.Context, api *client.ApiClient, subId int, databaseId int, d *schema.ResourceData) error {
	tags := make(map[string]string)
	tagResponse, err := api.Client.Tags.Get(ctx, subId, databaseId)
	if err != nil {
		return err
	}
	if tagResponse.Tags != nil {
		for _, t := range *tagResponse.Tags {
			tags[redis.StringValue(t.Key)] = redis.StringValue(t.Value)
		}
	}
	return d.Set("tags", tags)
}

func WriteTags(ctx context.Context, api *client.ApiClient, subId int, databaseId int, d *schema.ResourceData) error {
	tags := make([]*redisTags.Tag, 0)
	tState := d.Get("tags").(map[string]interface{})
	for k, v := range tState {
		tags = append(tags, &redisTags.Tag{
			Key:   redis.String(k),
			Value: redis.String(v.(string)),
		})
	}
	return api.Client.Tags.Put(ctx, subId, databaseId, redisTags.AllTags{Tags: &tags})
}

func ValidateTagsfunc(tagsRaw interface{}, _ cty.Path) diag.Diagnostics {
	tags := tagsRaw.(map[string]interface{})
	invalid := make([]string, 0)
	for k, v := range tags {
		if k != strings.ToLower(k) {
			invalid = append(invalid, k)
		}
		vStr := v.(string)
		if vStr != strings.ToLower(vStr) {
			invalid = append(invalid, vStr)
		}
	}

	if len(invalid) > 0 {
		return diag.Errorf("tag keys and values must be lower case, invalid entries: %s", strings.Join(invalid, ", "))
	}
	return nil
}
