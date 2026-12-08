package pro

import (
	"testing"

	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/assert"
)

func TestDatabaseStringSetFromAPI(t *testing.T) {
	for _, tc := range []struct {
		name   string
		values []*string
		want   []attr.Value
	}{
		{name: "omitted"},
		{name: "empty", values: []*string{}},
		{name: "null elements", values: []*string{nil}},
		{
			name:   "duplicates",
			values: []*string{redis.String("a"), redis.String("a")},
			want:   []attr.Value{types.StringValue("a")},
		},
		{
			name:   "non-null elements",
			values: []*string{redis.String(""), nil, redis.String("127.0.0.1/32")},
			want:   []attr.Value{types.StringValue(""), types.StringValue("127.0.0.1/32")},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := databaseStringSetFromAPI(tc.values)
			assert.False(t, got.IsNull())
			assert.False(t, got.IsUnknown())
			assert.ElementsMatch(t, tc.want, got.Elements())
		})
	}
}
