package iris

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
	_ basetypes.SetTypable  = MemoryFieldSetType{}
	_ basetypes.SetValuable = MemoryFieldSetValue{}
)

// MemoryFieldSetType is the type of a set of memory-type fields. The inline
// custom_memory_type block of a store and the standalone memory-type resource
// declare the same field block, so they share this type and convert their fields
// in one place.
type MemoryFieldSetType struct{ basetypes.SetType }

func NewMemoryFieldSetType() MemoryFieldSetType {
	return MemoryFieldSetType{SetType: basetypes.SetType{ElemType: memoryFieldElementType}}
}

func (t MemoryFieldSetType) Equal(other attr.Type) bool {
	otherType, ok := other.(MemoryFieldSetType)
	return ok && t.SetType.Equal(otherType.SetType)
}

func (t MemoryFieldSetType) String() string { return "rediscloud.iris.MemoryFieldSetType" }

func (t MemoryFieldSetType) ValueFromSet(_ context.Context, value basetypes.SetValue) (basetypes.SetValuable, diag.Diagnostics) {
	return MemoryFieldSetValue{SetValue: value}, nil
}

func (t MemoryFieldSetType) ValueFromTerraform(ctx context.Context, value tftypes.Value) (attr.Value, error) {
	converted, err := t.SetType.ValueFromTerraform(ctx, value)
	if err != nil {
		return nil, err
	}
	set, ok := converted.(basetypes.SetValue)
	if !ok {
		return nil, fmt.Errorf("unexpected value type %T, expected basetypes.SetValue", converted)
	}
	return MemoryFieldSetValue{SetValue: set}, nil
}

func (t MemoryFieldSetType) ValueType(context.Context) attr.Value { return MemoryFieldSetValue{} }

type MemoryFieldSetValue struct{ basetypes.SetValue }

func (v MemoryFieldSetValue) Equal(other attr.Value) bool {
	otherValue, ok := other.(MemoryFieldSetValue)
	return ok && v.SetValue.Equal(otherValue.SetValue)
}

func (v MemoryFieldSetValue) Type(context.Context) attr.Type { return NewMemoryFieldSetType() }

// ToTerraformValue keeps a zero-value model field typed when it represents null.
func (v MemoryFieldSetValue) ToTerraformValue(ctx context.Context) (tftypes.Value, error) {
	if v.IsNull() {
		return tftypes.NewValue(v.Type(ctx).TerraformType(ctx), nil), nil
	}
	return v.SetValue.ToTerraformValue(ctx)
}

// AsModels requires a known, non-null set; callers retain unknowns during planning.
func (v MemoryFieldSetValue) AsModels(ctx context.Context) ([]MemoryFieldModel, diag.Diagnostics) {
	var models []MemoryFieldModel
	diags := v.ElementsAs(ctx, &models, false)
	return models, diags
}

func NewMemoryFieldSet(ctx context.Context, models []MemoryFieldModel) (MemoryFieldSetValue, diag.Diagnostics) {
	set, diags := types.SetValueFrom(ctx, memoryFieldElementType, models)
	return MemoryFieldSetValue{SetValue: set}, diags
}

func NullMemoryFieldSet() MemoryFieldSetValue {
	return MemoryFieldSetValue{SetValue: types.SetNull(memoryFieldElementType)}
}

func UnknownMemoryFieldSet() MemoryFieldSetValue {
	return MemoryFieldSetValue{SetValue: types.SetUnknown(memoryFieldElementType)}
}
