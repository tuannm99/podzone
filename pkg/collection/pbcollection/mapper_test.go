package pbcollection

import (
	"testing"

	"github.com/stretchr/testify/require"

	pbcommonv1 "github.com/tuannm99/podzone/pkg/api/proto/common/v1"
	"github.com/tuannm99/podzone/pkg/collection"
)

func TestToQuery(t *testing.T) {
	t.Parallel()
	require.Equal(t, collection.Query{}.Normalize(), ToQuery(nil))

	query := ToQuery(&pbcommonv1.CollectionRequest{
		Page: 2, PageSize: 8, Search: "print", SortBy: "name",
		SortDirection: pbcommonv1.SortDirection_SORT_DIRECTION_ASC,
		Filters: []*pbcommonv1.CollectionFilter{
			nil,
			{Field: "status", Operator: pbcommonv1.FilterOperator_FILTER_OPERATOR_IN, Values: []string{"a", "b"}},
		},
	})
	require.Equal(t, collection.Query{
		Page: 2, PageSize: 8, Search: "print", SortBy: "name", SortDirection: collection.SortAscending,
		Filters: []collection.Filter{{Field: "status", Operator: collection.FilterIn, Values: []string{"a", "b"}}},
	}, query)
}

// An operator that is added to the contract must be mapped here.
func TestEveryOperatorIsMapped(t *testing.T) {
	t.Parallel()
	for number, name := range pbcommonv1.FilterOperator_name {
		operator := toFilterOperator(pbcommonv1.FilterOperator(number))
		require.Equal(t, number == 0, operator == "", name)
	}
}
