package ordering

import (
	"context"
	"crypto/rand"
	"encoding/hex"

	"github.com/metap-org/metap/pkg/action"

	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/records"
)

type shareInput struct {
	// Open is false to close the page. The link that the buyer has then stops working for good.
	Open bool `json:"open"`
}

type sharedOrder struct {
	ShareKey optional `json:"shareKey"`
}

// share opens the page of an order for its buyer, or closes it. A page that is open keeps its link.
func (s service) share(ctx context.Context, a *action.Ctx, _ orderData, in shareInput) (sharedOrder, error) {
	var out sharedOrder
	err := s.alone(ctx, a, a.ID, func(ctx context.Context) error {
		// Another change may have ended while this one waited for the lock.
		if err := a.LoadRecord(ctx, &out); err != nil {
			return err
		}
		if in.Open == (out.ShareKey != "") {
			return nil
		}
		before := records.Object(out)
		out.ShareKey = ""
		if in.Open {
			out.ShareKey = optional(newKey())
		}
		return update(ctx, a, entities.Orders, a.ID, a.Current.Version, before, records.Object(out))
	})
	return out, asError(err)
}

// newKey opens a page for whoever knows it.
func newKey() string {
	key := make([]byte, 20)
	_, _ = rand.Read(key) // It never fails.
	return hex.EncodeToString(key)
}
