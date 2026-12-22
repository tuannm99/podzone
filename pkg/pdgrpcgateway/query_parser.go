package pdgrpcgateway

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/grpc-ecosystem/grpc-gateway/v2/utilities"
	"google.golang.org/protobuf/proto"

	pbcommonv1 "github.com/tuannm99/podzone/pkg/api/proto/common/v1"
)

const (
	collectionFilterPrefix = "collection.filters["
	maxCollectionFilters   = 100
)

// collectionQueryParser adds collection.filters[N].field, .operator and .values.
// The default parser drops them without an error, because they are a list of
// messages.
type collectionQueryParser struct {
	runtime.DefaultQueryParser
}

func (p *collectionQueryParser) Parse(
	target proto.Message,
	values url.Values,
	filter *utilities.DoubleArray,
) error {
	others := make(url.Values, len(values))
	hasFilters := false
	for key, value := range values {
		if strings.HasPrefix(key, collectionFilterPrefix) {
			hasFilters = true
			continue
		}
		others[key] = value
	}
	if err := p.DefaultQueryParser.Parse(target, others, filter); err != nil {
		return err
	}
	if !hasFilters {
		return nil
	}

	message := target.ProtoReflect()
	field := message.Descriptor().Fields().ByName("collection")
	if field == nil || field.Message() == nil {
		return nil
	}
	query, ok := message.Mutable(field).Message().Interface().(*pbcommonv1.CollectionRequest)
	if !ok {
		return nil
	}
	for index := range maxCollectionFilters {
		prefix := fmt.Sprintf("%s%d].", collectionFilterPrefix, index)
		name := values.Get(prefix + "field")
		if name == "" {
			continue
		}
		operator, ok := pbcommonv1.FilterOperator_value[values.Get(prefix+"operator")]
		if !ok {
			return fmt.Errorf("invalid operator in collection filter %q", name)
		}
		query.Filters = append(query.Filters, &pbcommonv1.CollectionFilter{
			Field:    name,
			Operator: pbcommonv1.FilterOperator(operator),
			Values:   values[prefix+"values"],
		})
	}
	return nil
}
