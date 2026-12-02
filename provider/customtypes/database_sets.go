package customtypes

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

var (
	_ basetypes.SetTypable  = DatabaseAlertSetType{}
	_ basetypes.SetValuable = DatabaseAlertSetValue{}
	_ basetypes.SetTypable  = DatabaseModuleSetType{}
	_ basetypes.SetValuable = DatabaseModuleSetValue{}
)

// DatabaseAlertModel describes a database alert.
type DatabaseAlertModel struct {
	Name  types.String `tfsdk:"name"`
	Value types.Int64  `tfsdk:"value"`
}

// DatabaseModuleModel describes a database module.
type DatabaseModuleModel struct {
	Name types.String `tfsdk:"name"`
}

var alertElementType = types.ObjectType{AttrTypes: AttrTypesOf(DatabaseAlertModel{})}

// DatabaseAlertSetType is the custom set type for the alert block.
type DatabaseAlertSetType struct{ basetypes.SetType }

// NewDatabaseAlertSetType returns the custom type used by the alert block.
func NewDatabaseAlertSetType() DatabaseAlertSetType {
	return DatabaseAlertSetType{SetType: basetypes.SetType{ElemType: alertElementType}}
}

func (t DatabaseAlertSetType) Equal(other attr.Type) bool {
	otherType, ok := other.(DatabaseAlertSetType)
	return ok && t.SetType.Equal(otherType.SetType)
}

func (t DatabaseAlertSetType) String() string { return "rediscloud.customtypes.DatabaseAlertSetType" }

func (t DatabaseAlertSetType) ValueFromSet(_ context.Context, value basetypes.SetValue) (basetypes.SetValuable, diag.Diagnostics) {
	return DatabaseAlertSetValue{SetValue: value}, nil
}

func (t DatabaseAlertSetType) ValueFromTerraform(ctx context.Context, value tftypes.Value) (attr.Value, error) {
	converted, err := t.SetType.ValueFromTerraform(ctx, value)
	if err != nil {
		return nil, err
	}
	set, ok := converted.(basetypes.SetValue)
	if !ok {
		return nil, fmt.Errorf("unexpected value type %T, expected basetypes.SetValue", converted)
	}
	return DatabaseAlertSetValue{SetValue: set}, nil
}

func (t DatabaseAlertSetType) ValueType(context.Context) attr.Value { return DatabaseAlertSetValue{} }

// DatabaseAlertSetValue is a set of alert blocks.
type DatabaseAlertSetValue struct{ basetypes.SetValue }

func (v DatabaseAlertSetValue) Equal(other attr.Value) bool {
	otherValue, ok := other.(DatabaseAlertSetValue)
	return ok && v.SetValue.Equal(otherValue.SetValue)
}

func (v DatabaseAlertSetValue) Type(context.Context) attr.Type { return NewDatabaseAlertSetType() }

func (v DatabaseAlertSetValue) ToTerraformValue(ctx context.Context) (tftypes.Value, error) {
	if v.IsNull() {
		return tftypes.NewValue(v.Type(ctx).TerraformType(ctx), nil), nil
	}
	return v.SetValue.ToTerraformValue(ctx)
}

// AsModels decodes a known alert set. Callers check null and unknown first.
func (v DatabaseAlertSetValue) AsModels(ctx context.Context) ([]DatabaseAlertModel, diag.Diagnostics) {
	var models []DatabaseAlertModel
	diags := v.ElementsAs(ctx, &models, false)
	return models, diags
}

// NewDatabaseAlertSet converts alert models to a Terraform set.
func NewDatabaseAlertSet(ctx context.Context, models []DatabaseAlertModel) (DatabaseAlertSetValue, diag.Diagnostics) {
	set, diags := types.SetValueFrom(ctx, alertElementType, models)
	return DatabaseAlertSetValue{SetValue: set}, diags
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

// AsModels decodes a known module set. Callers check null and unknown first.
func (v DatabaseModuleSetValue) AsModels(ctx context.Context) ([]DatabaseModuleModel, diag.Diagnostics) {
	var models []DatabaseModuleModel
	diags := v.ElementsAs(ctx, &models, false)
	return models, diags
}

// NewDatabaseModuleSet converts module models to a Terraform set.
func NewDatabaseModuleSet(ctx context.Context, models []DatabaseModuleModel) (DatabaseModuleSetValue, diag.Diagnostics) {
	set, diags := types.SetValueFrom(ctx, moduleElementType, models)
	return DatabaseModuleSetValue{SetValue: set}, diags
}
