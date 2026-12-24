package guard

import (
	"github.com/metap-org/metap/pkg/action"

	"github.com/tuannm99/podzone/internal/podzone/entities"
)

// All puts every guard of the service in front of the records.
func All(records action.Backend, workspaces Workspaces) action.Backend {
	records = Limited{Backend: records, Workspaces: workspaces}
	return ActionsOnly{
		Backend: StoreRecord{Backend: Partner{Backend: Note{Backend: Store{Backend: Catalog{Backend: records}}}}},
		Entities: []string{
			entities.Orders, entities.OrderContacts, entities.OrderLines, entities.Fulfillments,
			entities.Checkouts,
			entities.Pictures, entities.Designs, entities.Revisions, entities.Images,
		},
	}
}
