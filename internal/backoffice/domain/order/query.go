package order

import "github.com/tuannm99/podzone/pkg/collection"

type ListOrderPageQuery struct {
	StoreID    string
	Collection collection.Query
}
