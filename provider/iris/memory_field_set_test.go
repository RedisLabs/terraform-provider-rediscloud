package iris

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

// The field set is the same value whichever resource built it, round-trips through
// its models, and stays a typed null when a model leaves it unset.
func TestMemoryFieldSetValue(t *testing.T) {
	ctx := context.Background()
	models := []MemoryFieldModel{
		{Name: types.StringValue("topic"), Description: types.StringValue("Topic"), Type: types.StringValue("STRING")},
		{Name: types.StringValue("score"), Description: types.StringValue("Score"), Type: types.StringValue("FLOAT")},
	}
	set, d := NewMemoryFieldSet(ctx, models)
	require.False(t, d.HasError(), d)
	require.True(t, NewMemoryFieldSetType().Equal(set.Type(ctx)))

	back, d := set.AsModels(ctx)
	require.False(t, d.HasError(), d)
	require.ElementsMatch(t, models, back)

	fromAPI, d := memoryFieldsFromAPI(ctx, []memoryField{{Name: "score", Description: "Score", Type: "FLOAT"}, {Name: "topic", Description: "Topic", Type: "STRING"}})
	require.False(t, d.HasError(), d)
	require.True(t, set.Equal(fromAPI), "sets are order independent")
	require.False(t, set.Equal(set.SetValue), "a plain set is not a memory field set")

	// A zero value, as in an unset model field, is still a null of the field set type.
	raw, err := MemoryFieldSetValue{}.ToTerraformValue(ctx)
	require.NoError(t, err)
	require.True(t, raw.IsNull())
	require.True(t, raw.Type().Equal(NewMemoryFieldSetType().TerraformType(ctx)))
	require.True(t, NullMemoryFieldSet().IsNull())
	require.True(t, UnknownMemoryFieldSet().IsUnknown())
}
