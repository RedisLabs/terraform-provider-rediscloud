package customtypes

import (
	"context"
	"fmt"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/RedisLabs/rediscloud-go-api/service/databases"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

var (
	_ basetypes.SetTypable  = DatabaseAlertSetType{}
	_ basetypes.SetValuable = DatabaseAlertSetValue{}
)

// DatabaseAlertModel describes a database alert.
type DatabaseAlertModel struct {
	Name  types.String `tfsdk:"name"`
	Value types.Int64  `tfsdk:"value"`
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

func DatabaseAlertSetNull() DatabaseAlertSetValue {
	return DatabaseAlertSetValue{SetValue: types.SetNull(alertElementType)}
}

// NewDatabaseAlertSet converts alert models to a Terraform set.
func NewDatabaseAlertSet(ctx context.Context, models []DatabaseAlertModel) (DatabaseAlertSetValue, diag.Diagnostics) {
	set, diags := types.SetValueFrom(ctx, alertElementType, models)
	return DatabaseAlertSetValue{SetValue: set}, diags
}

// DatabaseAlertsFromAPI maps database alerts to a known set, empty when the API returns none.
func DatabaseAlertsFromAPI(ctx context.Context, alerts []*databases.Alert) (DatabaseAlertSetValue, diag.Diagnostics) {
	models := make([]DatabaseAlertModel, 0, len(alerts))
	for _, a := range alerts {
		models = append(models, DatabaseAlertModel{
			Name:  types.StringValue(redis.StringValue(a.Name)),
			Value: types.Int64Value(int64(redis.IntValue(a.Value))),
		})
	}
	return NewDatabaseAlertSet(ctx, DistinctSetElements(models))
}
