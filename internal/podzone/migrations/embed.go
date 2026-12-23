// Package migrations holds the SQL of the podzone service. `podzone migrate generate <name>`
// writes the files from the entities. tenant-manager runs them in each new workspace database.
package migrations

import "embed"

// FS is this directory.
//
//go:embed *
var FS embed.FS
