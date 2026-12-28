// Package roles says what each role may do. A new workspace gets the roles from the migrations of
// this service, because tenant-manager makes its database while the service runs. The test compares
// the two. The role admin comes with metap and may do everything.
package roles

import (
	"github.com/metap-org/metap/pkg/bootstrap"

	"github.com/tuannm99/podzone/internal/podzone/entities"
)

// Member is held in the workspace, so it works in all stores: it must never get a right on a store
// or its records. Everybody who works in a store needs it too, to read the partners.
const Member = "member"

// Roles that a person holds in single stores.
const (
	StoreManager = "store_manager"
	Designer     = "designer"
	Operator     = "operator"
	Viewer       = "viewer"
)

// InStore are the roles of a store.
var InStore = []string{StoreManager, Designer, Operator, Viewer}

// Declaration is what every workspace starts with. An admin can change it there.
func Declaration() bootstrap.Bootstrap {
	grants := []bootstrap.Grant{
		{Role: Member, Entities: []string{entities.Partners}, Actions: []string{"read"}},
		// A new store is for an admin: nobody has a role in it yet.
		{Role: StoreManager, Entities: []string{entities.Stores}, Actions: []string{"update", "transition"}},
	}
	for _, role := range InStore {
		grants = append(grants, bootstrap.Grant{
			Role: role, Entities: []string{entities.Stores}, Actions: []string{"read"},
		})
	}
	grants = append(grants, StoreRecords(entities.Products, Designer)...)
	grants = append(grants, StoreRecords(entities.Variants, Designer)...)
	for _, entity := range []string{entities.Orders, entities.OrderLines, entities.Fulfillments} {
		for _, role := range InStore {
			grants = append(grants, bootstrap.Grant{Role: role, Entities: []string{entity}, Actions: []string{"read"}})
		}
	}
	for _, entity := range []string{entities.Pictures, entities.Designs, entities.Revisions, entities.Images} {
		for _, role := range InStore {
			grants = append(grants, bootstrap.Grant{Role: role, Entities: []string{entity}, Actions: []string{"read"}})
		}
		for _, role := range []string{StoreManager, Designer} {
			grants = append(grants, bootstrap.Grant{
				Role: role, Entities: []string{entity}, Actions: []string{"create", "update"},
			})
		}
	}
	for _, role := range []string{StoreManager, Operator} {
		grants = append(grants,
			// Its reference can say more about a buyer than the other roles may know.
			bootstrap.Grant{
				Role: role, Entities: []string{entities.Refunds}, Actions: []string{"read", "create", "update"},
			},
			// Nothing deletes an order.
			bootstrap.Grant{
				Role:     role,
				Entities: []string{entities.Orders, entities.OrderLines, entities.Fulfillments},
				Actions:  []string{"create", "update"},
			},
			// How to reach a buyer is only for those who work on orders.
			bootstrap.Grant{
				Role: role, Entities: []string{entities.OrderContacts}, Actions: []string{"read", "create", "update"},
			},
			// A checkout has the address of its buyer too. Buyers make them, and people only try again.
			bootstrap.Grant{
				Role: role, Entities: []string{entities.Checkouts}, Actions: []string{"read", "update"},
			},
			// People write the same into notes. Update is for the action that removes a buyer: guard.Note
			// refuses every other change.
			bootstrap.Grant{
				Role: role, Entities: []string{entities.OrderNotes}, Actions: []string{"read", "create", "update"},
			},
		)
	}
	return bootstrap.Bootstrap{Roles: append([]string{Member}, InStore...), Grants: grants}
}

// StoreRecords is what the roles of a store may do with an entity made by entities.StoreRecord: all
// read it, and the store manager and the writers do everything.
func StoreRecords(entity string, writers ...string) []bootstrap.Grant {
	grants := make([]bootstrap.Grant, 0, len(InStore)+len(writers)+1)
	for _, role := range InStore {
		grants = append(grants, bootstrap.Grant{
			Role: role, Entities: []string{entity}, Actions: []string{"read"},
		})
	}
	for _, role := range append([]string{StoreManager}, writers...) {
		grants = append(grants, bootstrap.Grant{
			Role: role, Entities: []string{entity},
			Actions: []string{"create", "update", "delete", "transition"},
		})
	}
	return grants
}

func init() { bootstrap.Submit(Declaration) }
