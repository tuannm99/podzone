package guard

import (
	"github.com/metap-org/metap/pkg/action"

	"github.com/tuannm99/podzone/internal/podzone/entities"
)

// All puts every guard of the service in front of the records.
func All(records action.Backend, workspaces Workspaces, sends Sends) action.Backend {
	records = Limited{Backend: records, Workspaces: workspaces}
	records = Store{Backend: Catalog{Backend: records}, Sends: sends}
	return ActionsOnly{
		Backend: StoreRecord{Backend: Partner{Backend: Note{Backend: records}}},
		Entities: []string{
			entities.Orders, entities.OrderContacts, entities.OrderLines, entities.Fulfillments,
			entities.Refunds,
			entities.Checkouts,
			entities.Pictures, entities.Designs, entities.Revisions, entities.Images,
		},
	}
}
