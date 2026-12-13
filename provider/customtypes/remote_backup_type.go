package customtypes

import (
	"context"
	"fmt"
	"time"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/RedisLabs/rediscloud-go-api/service/databases"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

var (
	_ basetypes.ListTypable  = RemoteBackupListType{}
	_ basetypes.ListValuable = RemoteBackupListValue{}
)

// RemoteBackupModel is the remote_backup nested block.
type RemoteBackupModel struct {
	Interval    types.String `tfsdk:"interval"`
	TimeUTC     types.String `tfsdk:"time_utc"`
	StorageType types.String `tfsdk:"storage_type"`
	StoragePath types.String `tfsdk:"storage_path"`
}

var remoteBackupElementType = types.ObjectType{AttrTypes: AttrTypesOf(RemoteBackupModel{})}

// RemoteBackupListType is the custom list type for the remote_backup block.
type RemoteBackupListType struct{ basetypes.ListType }

// NewRemoteBackupListType returns the custom type used by the remote_backup block.
func NewRemoteBackupListType() RemoteBackupListType {
	return RemoteBackupListType{ListType: basetypes.ListType{ElemType: remoteBackupElementType}}
}

func (t RemoteBackupListType) Equal(other attr.Type) bool {
	otherType, ok := other.(RemoteBackupListType)
	return ok && t.ListType.Equal(otherType.ListType)
}

func (t RemoteBackupListType) String() string { return "rediscloud.customtypes.RemoteBackupListType" }

func (t RemoteBackupListType) ValueFromList(_ context.Context, value basetypes.ListValue) (basetypes.ListValuable, diag.Diagnostics) {
	return RemoteBackupListValue{ListValue: value}, nil
}

func (t RemoteBackupListType) ValueFromTerraform(ctx context.Context, value tftypes.Value) (attr.Value, error) {
	converted, err := t.ListType.ValueFromTerraform(ctx, value)
	if err != nil {
		return nil, err
	}
	list, ok := converted.(basetypes.ListValue)
	if !ok {
		return nil, fmt.Errorf("unexpected value type %T, expected basetypes.ListValue", converted)
	}
	return RemoteBackupListValue{ListValue: list}, nil
}

func (t RemoteBackupListType) ValueType(context.Context) attr.Value { return RemoteBackupListValue{} }

// RemoteBackupListValue is a list of remote_backup blocks.
type RemoteBackupListValue struct{ basetypes.ListValue }

func (v RemoteBackupListValue) Equal(other attr.Value) bool {
	otherValue, ok := other.(RemoteBackupListValue)
	return ok && v.ListValue.Equal(otherValue.ListValue)
}

func (v RemoteBackupListValue) Type(context.Context) attr.Type { return NewRemoteBackupListType() }

func (v RemoteBackupListValue) ToTerraformValue(ctx context.Context) (tftypes.Value, error) {
	if v.IsNull() {
		return tftypes.NewValue(v.Type(ctx).TerraformType(ctx), nil), nil
	}
	return v.ListValue.ToTerraformValue(ctx)
}

// AsModels decodes a known remote_backup list. Callers check null and unknown first.
func (v RemoteBackupListValue) AsModels(ctx context.Context) ([]RemoteBackupModel, diag.Diagnostics) {
	var models []RemoteBackupModel
	diags := v.ElementsAs(ctx, &models, false)
	return models, diags
}

// NewRemoteBackupList builds a known remote_backup list. A nil slice becomes an empty list.
func NewRemoteBackupList(ctx context.Context, models []RemoteBackupModel) (RemoteBackupListValue, diag.Diagnostics) {
	if models == nil {
		models = make([]RemoteBackupModel, 0)
	}
	list, diags := types.ListValueFrom(ctx, remoteBackupElementType, models)
	return RemoteBackupListValue{ListValue: list}, diags
}

func RemoteBackupListNull() RemoteBackupListValue {
	return RemoteBackupListValue{ListValue: types.ListNull(remoteBackupElementType)}
}

// RemoteBackupFromAPI maps the backup response. storage_type is not returned
// by the API, so the prior state value is kept. An absent backup stays null
// when the prior block was null, and becomes an empty list when a block is
// being cleared. An unconfigured time stays null even if the API supplies a default.
func RemoteBackupFromAPI(ctx context.Context, backup *databases.Backup, periodicBackupPath string, prior RemoteBackupListValue) (RemoteBackupListValue, diag.Diagnostics) {
	if periodicBackupPath != "" || backup == nil || !redis.BoolValue(backup.Enabled) {
		if prior.IsNull() || prior.IsUnknown() {
			return RemoteBackupListNull(), nil
		}
		return NewRemoteBackupList(ctx, nil)
	}

	storageType := types.StringValue("")
	timeUTC := types.StringPointerValue(backup.TimeUTC)
	if !prior.IsNull() && !prior.IsUnknown() {
		priorModels, diags := prior.AsModels(ctx)
		if diags.HasError() {
			return RemoteBackupListNull(), diags
		}
		if len(priorModels) == 1 {
			storageType = types.StringValue(priorModels[0].StorageType.ValueString())
			priorTime := priorModels[0].TimeUTC
			if !priorTime.IsUnknown() && priorTime.ValueString() == "" ||
				BackupTimesEquivalent(redis.StringValue(backup.Interval), priorTime.ValueString(), timeUTC.ValueString()) {
				timeUTC = priorTime
			}
		}
	}

	return NewRemoteBackupList(ctx, []RemoteBackupModel{{
		Interval:    types.StringValue(redis.StringValue(backup.Interval)),
		TimeUTC:     timeUTC,
		StorageType: storageType,
		StoragePath: types.StringValue(redis.StringValue(backup.Destination)),
	}})
}

// BackupTimesEquivalent reports the SDKv2 time_utc diff suppression for a
// 12-hour backup interval. The API returns the morning time when the
// configuration uses the afternoon time twelve hours later.
func BackupTimesEquivalent(interval, oldValue, newValue string) bool {
	if interval != databases.BackupIntervalEvery12Hours {
		return false
	}

	oldTime, err := time.Parse("15:04", oldValue)
	if err != nil {
		return false
	}
	newTime, err := time.Parse("15:04", newValue)
	if err != nil {
		return false
	}

	return oldTime.Minute() == newTime.Minute() && oldTime.Add(12*time.Hour).Hour() == newTime.Hour()
}
