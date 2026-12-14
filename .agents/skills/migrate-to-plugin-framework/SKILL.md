---
name: migrate-to-plugin-framework
description: >-
  Migrate Redis Cloud Terraform provider data sources and resources from
  terraform-plugin-sdk/v2 to terraform-plugin-framework while preserving the
  public schema and existing behaviour. Use for SDKv2-to-Framework
  migrations, new Framework resources or data sources, mux registration,
  Framework schemas and models, CRUD or state conversion, API-to-Framework
  mapping helpers including legacy flatten helpers, provider custom types,
  migration acceptance tests, and manual
  migration verification.
---

# Migrate to the Plugin Framework

Treat a migration as a compatibility change. Move ownership from the SDKv2
provider to the Framework provider while preserving the public Terraform shape
and existing behavior, except for the documented
[migration exceptions](#migration-exceptions).

Read `AGENTS.md` first for repository commands, branch policy, service ownership,
and manual-provider setup.

## Establish the baseline

1. Read the complete SDKv2 implementation, its tests, and every helper it calls.
   Use them as the behavioural specification rather than relying on the migration
   ticket.
2. Compare the schema field by field. Record names, types, collection kinds,
   cardinality, validators, defaults, conflicts, and Required, Optional, and
   Computed combinations.
3. Search the provider for sibling consumers of every nested shape and shared
   helper. A data source may expose a computed copy of a block that users
   configure on its resource.
4. Verify that files expected from a parent migration branch are present. Base a
   stacked migration on that parent rather than recreating its helpers.
5. Apply the documented [migration exceptions](#migration-exceptions) that
   match the implementation being migrated. Preserve existing behavior
   everywhere else.

For a filtered lookup, compare the legacy outcomes for no match, one match
and ambiguous matches. Include a selector that does not match and assert the
values returned from the selected API object. A positive fixture alone can
pass when the filter is ignored.

For helpers shared across resource families or regions, use distinct IDs and
scopes so a request to the wrong endpoint is observable. When a change touches
field ownership, compare the serialized payload on the targeted edit and again
after an unrelated edit. Check that the latter preserves independently managed
or create-only settings.

Trace operation-specific timeouts through to the API or waiter. Reuse prior
state for an unknown value only if that operation preserves the value. When a
schema version or replacement rule changes, verify the state upgrade path,
import identity, affected dependants and rollback limits against the released
implementation.

## Migration exceptions

The exceptions below intentionally change SDKv2 behavior during migration.
Apply an exception only when its stated conditions hold. Ask before introducing
any behavior change outside this list.

Each exception must explain when it applies, the required behavior change, and
why the change is intentional. For every applied exception, document the
previous behavior, new behavior, user impact, and reason in the PR description
and changelog, and add regression coverage.

1. **Retain missing managed resources in state.** When an SDKv2 implementation
   clears the ID because a managed resource is missing during Read, retain the
   existing state and return an error after any required retries. This applies
   the [managed-resource Read policy](../../../AGENTS.md#provider-engineering-caveats)
   because resources recorded in state are expected to remain under Terraform's
   exclusive management. Refresh and plan now fail instead of accepting the
   disappearance and allowing Terraform to plan recreation. Retry absence first
   where backend reads may be eventually consistent.

## Preserve the SDKv2 schema shape

The provider mux speaks protocol v6, so the Framework can serve nested attributes,
but a migration must not change the public shape of a field. Translate SDKv2
collection shapes according to whether each field is computed-only or configurable:

- Convert computed-only `TypeList` or `TypeSet` with
  `Elem: &schema.Resource{}` to `schema.ListAttribute` or `schema.SetAttribute`
  with `Computed: true` and an object `ElementType`. Computed-only means
  `Computed: true` with neither `Required` nor `Optional` set.
- Convert configurable object blocks to `schema.ListNestedBlock` or
  `schema.SetNestedBlock`. Optional-and-Computed collections are configurable.
- Do not use `schema.ListNestedAttribute` or `schema.SetNestedAttribute` for a
  migrated field. A nested attribute changes the field's configuration syntax and
  exported schema. Use plain list and set attributes with object elements. A new
  resource with no SDKv2 predecessor may use nested attributes.
- Convert primitive lists and sets to `schema.ListAttribute` and
  `schema.SetAttribute` with an `ElementType`.
- Convert primitive maps to `schema.MapAttribute`.

SDKv2 exposes computed-only object collections as attributes by default. A block
declaration makes a deferred data-source read plan these collections as empty
instead of unknown. List indexing can then fail, and `length(...)` can incorrectly
return zero. Follow the
[computed-block migration guidance](https://developer.hashicorp.com/terraform/plugin/framework/migrating/attributes-blocks/blocks-computed).

Preserve the public block and attribute names, nesting, collection kind, and
configuration semantics exactly. Check the exported SDKv2 schema when `ConfigMode`
is set explicitly. Similar subscription types do not necessarily give a field
the same Required, Optional, or Computed flags, so verify each schema independently.

Keep descriptions meaningful in code you touch. Update generated or published
documentation only when the schema or its wording actually changes.

## Place and register the implementation

Put a migrated implementation in its resource-family package. Use a focused file
layout unless the package already has an established equivalent:

- `datasource_<name>.go`, `datasource_<name>_model.go`, and
  `datasource_<name>_read.go` for a data source.
- `resource_<name>.go`, `resource_<name>_model.go`, and
  `resource_<name>_crud.go` for a resource.

Add compile-time assertions for every Framework interface the implementation
supports. Configure the API client through `Configure`, and derive the Terraform
type name from `req.ProviderTypeName` plus the public suffix.

Register the constructor in `provider/framework_provider.go`. Remove the SDKv2
registration from `provider/sdk_provider.go` and leave its existing Framework
ownership marker. Delete the old SDKv2 implementation only after searching for
remaining callers of its helpers.

Framework resources and data sources do not receive an implicit `id` attribute.
For a migrated implementation, declare a computed string `id` as the SDKv2
implementation exposed one implicitly; existing configurations and state may reference it.
For a new implementation with no SDKv2 predecessor, add `id` only when the value
has a useful domain meaning.

## Map values without changing state semantics

Match the value written by the SDKv2 code, including its treatment of missing API
fields:

- Preserve empty strings when SDKv2 wrote `""`. Do not replace them with null
  simply because pointer-based Framework constructors make that convenient.
- Use a pointer constructor only when SDKv2 genuinely left the attribute absent.
- Preserve zero values for integer fields when that was the previous behaviour.
- Keep existing special defaults, such as a boolean that defaults to true when
  the API omits it.
- Prefer constants from `rediscloud-go-api` to duplicated status or enum strings.

Acceptance checks alone do not prove empty-string compatibility. Terraform's
testing helpers can treat an absent value as equivalent to `""` in common
resource-attribute checks. Inspect the SDKv2 assignment and use a state check
that distinguishes known empty strings from null when the distinction matters.

Use the project marker `//TODO(TF3.0) make <field> nullable` for all fields kept
as an empty string solely for backward compatibility and expected to become null
in the next major version.

When a resource field is supplied by configuration but never returned by the
API, leave its existing model value untouched during reads. Assigning a null
value erases configuration that SDKv2 previously retained in state.

## Name mapping helpers by result and direction

Rename an SDKv2-style `flattenX` helper when a migration moves, replaces, or
otherwise changes it. Do not introduce new `flatten` names in Framework code.

Name an API-to-Framework mapper `<Domain>FromAPI`. Use the natural singular or
plural domain name to describe the returned value. Do not add `List`, `Set`,
`Map`, or `Object` merely to restate the Terraform return type. The function
signature and schema already communicate the representation, and omitting it
keeps the name stable if the representation changes. For example, use
`PricingFromAPI`, `ResourceTagsFromAPI`, `CloudProvidersFromAPI`, and
`cloudRegionsFromAPI`.

When two mappers operate on the same domain, qualify them by consumer or purpose
rather than collection kind.

Keep `NewX` for a real constructor that returns the named custom type or value it
creates. `NewMaintenanceList`, for example, constructs a
`MaintenanceListValue`; it is not an ordinary mapper returning `types.List`.
Keep collection terms in custom type and constructor names when the
representation is part of the named type's identity.

Update callers, comments, and test names with the helper. Limit the rename to
helpers touched by the migration rather than sweeping unrelated legacy code.

## Choose a strategy for nested collections

Choose ordinary Framework values or reusable custom types by inspecting every
resource and data source that uses the shape. Choose attribute versus block
separately for each field using the schema-shape rules above. A shared custom type
may back a computed attribute in a data source and a configurable block in a
resource.

Share a custom type only when those consumers expose the same Terraform element
shape. Related blocks with different nested fields require different Framework
types. Do not add a field to one schema solely to make its type reusable; treat a
computed-only variant as a computed shape instead.

### Configurable shapes

Create a reusable Framework custom collection type when the nested shape is user
configurable somewhere. Required, Optional, or Optional-and-Computed blocks fall
into this category. Maintenance windows are the representative subscription
shape: a data source reads them as computed data, while subscription resources
accept them as configuration.

Apply this decision recursively to nested object collections. If a configurable
custom block contains another configurable list or set of objects, give the
nested collection its own custom type so the parent model exposes a typed value
with its own `AsModels`. Keep primitive collections as ordinary Framework values
unless they need additional domain behaviour.

Introduce the custom type in whichever migration reaches the shared shape first.
Prefer introducing it with the data-source migration when possible. The later
resource migration can then consume the same typed value and avoids carrying the
type implementation in its own already-large diff.

Use a custom list type when callers need the whole list as a domain value:

1. Define `XListType` and `XListValue` by embedding `basetypes.ListType` and
   `basetypes.ListValue`.
2. Implement the Framework conversion, equality, and type methods required by
   `basetypes.ListTypable` and `basetypes.ListValuable`. Add compile-time
   interface assertions.
3. Set `CustomType` on the field's `schema.ListAttribute` or
   `schema.ListNestedBlock`, and use `XListValue` in the containing `tfsdk` model.
   For a computed attribute, also set `Computed: true` and take `ElementType` from
   the custom list type's `ElementType()`.
4. Represent element data with `tfsdk`-tagged model structs. Construct the
   collection from those models as described in the shared rules below.
5. Add `AsModels(ctx) ([]XModel, diag.Diagnostics)` to the list value and decode
   through the embedded `ElementsAs` method.

Do not override `Elements()`. Its signature belongs to the Framework value
interface and must continue to return `[]attr.Value`. Do not add a custom element
type merely to avoid casts in provider code. `AsModels` supplies typed access to
the complete collection while ordinary object elements retain standard Framework
behaviour. Callers that need one element can index the returned model slice.

Require callers to check `IsNull()` and `IsUnknown()` before using `AsModels`, and
propagate its diagnostics. Constructors must preserve null and unknown states
rather than converting them to empty known lists.

### Strictly computed shapes

Keep ordinary Framework collection values when a nested shape is computed in
every resource and data source. Pricing is the representative subscription
shape. It is returned by the API and is never user configuration, so a provider
custom type adds no useful configuration or CRUD boundary.

Still give the element a `tfsdk`-tagged model such as `PricingModel`. Derive the
element attribute map with `customtypes.AttrTypesOf(PricingModel{})`. This keeps
the model as the source of attribute names and types so mapping code does not
repeat hardcoded string keys. Wrap the map in `types.ObjectType` and reuse that
object type as the computed attribute's `ElementType` and in the API mapper.
Store the value in a normal `types.List` or `types.Set` model field.

`AttrTypesOf` expects model fields that implement `attr.Value`. A zero
`types.String`, `types.Int64`, or similar scalar can report its type directly. A
list or set field must be seeded with its element type because an uninitialised
collection cannot describe that element type.

### Rules shared by both strategies

- Map API values into a non-nil model slice such as
  `make([]PricingModel, 0, len(apiValues))`, then convert the complete slice with
  the matching whole-collection function, such as `types.ListValueFrom` or
  `types.SetValueFrom`. Prefer this to converting each model with
  `types.ObjectValueFrom` and manually assembling `[]attr.Value`. The
  whole-collection function centralises conversion diagnostics, and the non-nil
  empty slice preserves a known empty Terraform collection when the API returns
  no values. Use per-element conversion only when an element needs custom logic
  or element-specific diagnostic handling.
- Sort API results before creating a Terraform list when the API does not
  guarantee order. Use a composite key containing every field needed to produce
  a stable result.
- Preserve null, unknown, empty, and known states deliberately.
- Return diagnostics from Framework conversion functions immediately when they
  contain errors.

For a custom collection, test type equality, Terraform conversion, null and
unknown handling, API-to-value construction, and `AsModels`. For a computed-only
collection, test model decoding, empty and nil responses, value compatibility,
and deterministic ordering.

## Share and retire helpers carefully

Put Framework helpers used by more than one package in `provider/utils`, and put
reusable Framework custom types in `provider/customtypes`. Reuse an existing
helper only after confirming that its null handling, ordering, and element shape
match the migration.

Search the entire provider before removing an SDKv2 helper or constant. Other
SDKv2 resources may still require its map-based return value even when Framework
code has moved to `attr.Value`. If a remaining caller can use an identical shared
helper, repoint that caller and then remove the duplicate. Otherwise leave the
SDKv2 helper in place until its final caller migrates and just add a reminder
comment for that.

## Preserve Framework resource lifecycle behaviour

After a successful mutation, save the confirmed identity and known planned
values. Leave the full API refresh to `Read` when the write response and plan
are sufficient. Fetch computed values that can change and remain unknown,
using a targeted read if the write response omits them. Reuse prior state for
an unknown computed field only when the operation preserves that value.

A readiness check establishes whether the remote operation has finished.
If a read is also needed to fill missing computed fields, merge only those
fields into response state. A stale read must preserve known planned values.

An SDKv2 resource may have refreshed inside Create or Update and silently
accepted an API value that differed from configuration. Removing that refresh
can expose the discrepancy on the next plan. Reproduce it with the affected
field and decide case by case whether the API or provider needs a correction.

For partial updates, start with an empty request and populate each changed
field independently. Check the endpoint contract for required companion
fields. Test the serialized payload for an update that changes one field.

Apply these resource rules:

- For a missing managed resource during `Read`, follow the corresponding entry
  in [Migration exceptions](#migration-exceptions).
- Continue to propagate NotFound from `Delete` unless the existing resource
  deliberately does otherwise. These resources assume Terraform owns their
  lifecycle.
- Continue using `terraform-plugin-sdk/v2/helper/retry` for state polling. There
  is no need to replace a working `retry.StateChangeConf` merely because the
  resource itself uses the Framework.
- After a remote Create returns an ID, persist valid response state containing
  that ID and the values already known before starting a readiness wait or final
  refresh. Assigning an ID to a Go model does not save Framework response state.
  A later readiness, refresh, or model-conversion error must return diagnostics
  while retaining ownership of the created object. Preserve the identifier and
  last observed values when an Update fails after changing a remote object too.
  Add fake-API tests for failures during readiness polling and the final refresh
  that assert both the expected diagnostic and the retained resource ID.

For imports, implement `ResourceWithImportState` and verify any configuration-only
secret fields through the same ignore behaviour used by the existing acceptance
test.

## Update tests with the migration

When writing fake-API-backed resource or data-source unit tests, also read
[write-terraform-unit-tests](../write-terraform-unit-tests/SKILL.md). Apply it to
direct handler tests and `resource.UnitTest` cases.

Add table-driven unit tests for pure filters, mapping helpers, sort keys, custom
types, and model conversions. Keep those tests independent of Terraform and live
API credentials where possible.

Add a `<TypeName>SchemaMatchesModel` unit test for every migrated resource and
data source. Instantiate the implementation, call its `Schema` method, and
compare the complete schema type with a `types.ObjectType` derived from its
`tfsdk` model through `customtypes.AttrTypesOf`. Seed every list, set, or map
field with a correctly typed empty or null value from its mapper or constructor
because an uninitialised collection cannot report its element type. The complete
comparison must cover every schema name, every `tfsdk` tag, and their scalar and
collection types without requiring a live API.

For every custom nested block, also compare the custom type's `ElementType()`
with the corresponding schema `NestedObject.Type()`, and repeat that check
recursively for nested custom blocks. A block's `Type()` returns its configured
`CustomType` directly, so the complete top-level comparison does not independently
verify the manually declared nested object shape.

Also assert that computed-only object collections appear in `Schema.Attributes`
and configurable blocks appear in `Schema.Blocks`. Matching model value types
cannot distinguish those schema declarations.

For migrated data sources with computed object collections, add a plan-only
`resource.UnitTest` that defers the read to apply. For example, make a lookup input
unknown using `terraform_data`. Assert that collection lengths and references to
nested values remain unknown; include indexing for list collections. Use dummy
API credentials if configuration requires them, and keep the read deferred so the
test makes no API calls.

Acceptance tests use `terraform-plugin-testing` and run against a real account
only with `TF_ACC=1`. Keep these common pieces unless the existing test requires
more:

- `testhelpers.ProtoV6ProviderFactories()` for provider factories.
- `client.GetTestClient()` for destroy checks and sweepers.
- `utils.RandomWithPrefix()` or the package equivalent for test names.
- `envchecks.ComposePreChecks` with `envchecks.RedisCloudCheck` and every
  additional provider or environment check the scenario needs.

End each migrated resource's acceptance test with an explicit deletion step.
Use a configuration that removes the managed resource while retaining any parent
resources, then assert absence through the resource's API in the step's `Check`
function. Keep the parents until that check passes so their cleanup cannot hide
a failed child deletion.

Drive HCL through `config.StaticFile` or `config.StaticDirectory`. Put the HCL in
`testdata/*.tf` and declare variables there. Pass values with
`config.Variables`; do not interpolate a Go string with `fmt.Sprintf`.

For an automated provider upgrade check, use two `resource.TestStep`s. Apply
the first step with the pinned registry release that owns the type through
SDKv2. In the second, keep the provider source, configuration inputs and state
unchanged, select the candidate with step-scoped `ProtoV5ProviderFactories`,
and assert `plancheck.ExpectEmptyPlan()` in `ConfigPlanChecks.PreApply`.
Inspect the state values relevant to the migration as well.

For every acceptance test touched by a migration, define `ConfigVariables`
inline in each `resource.TestStep`:

```go
{
    ConfigFile: config.StaticFile("testdata/example.tf"),
    ConfigVariables: config.Variables{
        "name": config.StringVariable(name),
    },
}
```

Do not assign the variables map before `Steps`, and do not hide it behind a
helper. Repeat the literal when two steps pass the same values. A reader should
see the configuration inputs beside the exact step that consumes them.

Treat a testdata file as a reusable configuration shape rather than a single
scenario. Reuse one parameterised file when only values differ; create another
file when the HCL structure differs.

Give every migrated data source its own acceptance test case in the new
Framework package. When the SDKv2 test combined resource and data-source
coverage for convenience or speed, split that coverage during the migration.
The data-source test may provision the resource it needs, but make assertions
only about the data source. This keeps each scenario focused and lighter, while
parallel test execution removes the speed advantage of combining them.

## Verify the migration

Run checks in increasing order of cost:

1. Format changed Go files and run `git diff --check`.
2. Run unit tests for the migrated package and every shared helper or custom-type
   package changed by the migration.
3. Run `go build ./...`, `go vet ./...`, and `golangci-lint fmt --diff`.
4. Compare the resulting provider schema with the SDKv2 schema, especially
   attribute versus block declarations, list versus set kinds, and Required,
   Optional, and Computed flags.
5. Run the relevant acceptance tests when credentials and a live test account
   are available. Report missing credentials as a skipped verification rather
   than treating them as a passing test.

Verify migration parity locally against the live service with direct Terraform
configurations in gitignored `playground/`. Apply with the released SDKv2
implementation, then switch to the Framework build. Keep the provider source,
configuration, inputs, managed objects and Terraform state unchanged.
Both implementations must accept the configuration. Compare the actual
Terraform-visible state, including identity, values, relevant outputs, null
versus empty and meaningful ordering. The first unchanged-config plan must
also be empty. Treat any state difference as a compatibility failure unless
the rare exception has explicit approval and is documented under
[migration exceptions](#migration-exceptions).

Keep resource and data-source configurations in separate playground directories
when testing both. Apply the resource first so the data source can read it at
plan time. Authors and reviewers follow the shared
[testing responsibilities](../terraform-provider-testing/SKILL.md#author-and-reviewer-responsibilities)
and [comparison mechanics](../terraform-provider-testing/references/differential-testing.md)
for their respective live checks.

Before handing off, inspect the complete branch diff against its actual parent.
Confirm that registration moved exactly once, no SDKv2 callers were stranded,
and unrelated schema or documentation changes did not enter the migration.
