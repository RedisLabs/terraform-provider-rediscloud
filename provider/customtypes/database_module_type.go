package customtypes

import (
	"context"
	"fmt"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/RedisLabs/rediscloud-go-api/service/databases"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/attr/xattr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

var (
	_ xattr.ValidateableAttribute = DatabaseModuleSetValue{}
	_ basetypes.SetTypable        = DatabaseModuleSetType{}
	_ basetypes.SetValuable       = DatabaseModuleSetValue{}
)

// DatabaseModuleModel describes a database module.
type DatabaseModuleModel struct {
	Name types.String `tfsdk:"name"`
}

var moduleElementType = types.ObjectType{AttrTypes: AttrTypesOf(DatabaseModuleModel{})}

// DatabaseModuleSetType is the custom set type for the modules block.
type DatabaseModuleSetType struct{ basetypes.SetType }

// NewDatabaseModuleSetType returns the custom type used by the modules block.
func NewDatabaseModuleSetType() DatabaseModuleSetType {
	return DatabaseModuleSetType{SetType: basetypes.SetType{ElemType: moduleElementType}}
}

func (t DatabaseModuleSetType) Equal(other attr.Type) bool {
	otherType, ok := other.(DatabaseModuleSetType)
	return ok && t.SetType.Equal(otherType.SetType)
}

func (t DatabaseModuleSetType) String() string { return "rediscloud.customtypes.DatabaseModuleSetType" }

func (t DatabaseModuleSetType) ValueFromSet(_ context.Context, value basetypes.SetValue) (basetypes.SetValuable, diag.Diagnostics) {
	return DatabaseModuleSetValue{SetValue: value}, nil
}

func (t DatabaseModuleSetType) ValueFromTerraform(ctx context.Context, value tftypes.Value) (attr.Value, error) {
	converted, err := t.SetType.ValueFromTerraform(ctx, value)
	if err != nil {
		return nil, err
	}
	set, ok := converted.(basetypes.SetValue)
	if !ok {
		return nil, fmt.Errorf("unexpected value type %T, expected basetypes.SetValue", converted)
	}
	return DatabaseModuleSetValue{SetValue: set}, nil
}

func (t DatabaseModuleSetType) ValueType(context.Context) attr.Value { return DatabaseModuleSetValue{} }

// DatabaseModuleSetValue is a set of module blocks.
type DatabaseModuleSetValue struct{ basetypes.SetValue }

func (v DatabaseModuleSetValue) Equal(other attr.Value) bool {
	otherValue, ok := other.(DatabaseModuleSetValue)
	return ok && v.SetValue.Equal(otherValue.SetValue)
}

func (v DatabaseModuleSetValue) Type(context.Context) attr.Type { return NewDatabaseModuleSetType() }

func (v DatabaseModuleSetValue) ToTerraformValue(ctx context.Context) (tftypes.Value, error) {
	if v.IsNull() {
		return tftypes.NewValue(v.Type(ctx).TerraformType(ctx), nil), nil
	}
	return v.SetValue.ToTerraformValue(ctx)
}

// Protocol v5 represents modules as a set attribute, so its object fields cannot be marked required.
func (v DatabaseModuleSetValue) ValidateAttribute(_ context.Context, req xattr.ValidateAttributeRequest, resp *xattr.ValidateAttributeResponse) {
	for _, module := range v.Elements() {
		if module.IsUnknown() {
			continue
		}
		if !module.IsNull() {
			name := module.(types.Object).Attributes()["name"].(types.String)
			if name.IsUnknown() || name.ValueString() != "" {
				continue
			}
		}
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid module", "Each module must set name.")
		return
	}
}

// AsModels decodes a known module set. Callers check null and unknown first.
func (v DatabaseModuleSetValue) AsModels(ctx context.Context) ([]DatabaseModuleModel, diag.Diagnostics) {
	var models []DatabaseModuleModel
	diags := v.ElementsAs(ctx, &models, false)
	return models, diags
}

func DatabaseModuleSetNull() DatabaseModuleSetValue {
	return DatabaseModuleSetValue{SetValue: types.SetNull(moduleElementType)}
}

// NewDatabaseModuleSet converts module models to a Terraform set.
func NewDatabaseModuleSet(ctx context.Context, models []DatabaseModuleModel) (DatabaseModuleSetValue, diag.Diagnostics) {
	set, diags := types.SetValueFrom(ctx, moduleElementType, models)
	return DatabaseModuleSetValue{SetValue: set}, diags
}

// DatabaseModulesFromAPI maps database modules to a known set, empty when the API returns none.
func DatabaseModulesFromAPI(ctx context.Context, modules []*databases.Module) (DatabaseModuleSetValue, diag.Diagnostics) {
	models := make([]DatabaseModuleModel, 0, len(modules))
	for _, m := range modules {
		models = append(models, DatabaseModuleModel{
			Name: types.StringValue(redis.StringValue(m.Name)),
		})
	}
	return NewDatabaseModuleSet(ctx, DistinctSetElements(models))
}
