# Public provider review examples

| Review question | Evidence in this repository |
| --- | --- |
| Can computed object collections be indexed while a lookup is deferred? | [Deferred reads and protocol-v5 object collections](https://github.com/RedisLabs/terraform-provider-rediscloud/pull/1114). Inspect both the exported type and the value Terraform sees in the plan. |
| Can a positive lookup test pass even when the filter is ignored? | [Essentials subscription data source](https://github.com/RedisLabs/terraform-provider-rediscloud/pull/1028). Include a nonmatching selector and verify the resulting diagnostic or empty list expected by the contract. |
| Can a change affect a sibling resource? | [Pro subscription migration](https://github.com/RedisLabs/terraform-provider-rediscloud/pull/914). Use distinct IDs for Pro and Active-Active subscriptions when tracing shared helpers. |
| Does an unrelated edit overwrite a setting owned elsewhere? | [Active-Active database throughput](https://github.com/RedisLabs/terraform-provider-rediscloud/pull/1123). Inspect the request payload before and after an edit to a different field. |
