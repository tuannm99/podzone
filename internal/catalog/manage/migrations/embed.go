// Package migrations holds the SQL of `catalog manage`. `catalog migrate generate <name>` writes the files from the
// entities.
package migrations

import "embed"

// FS is this directory.
//
//go:embed *
var FS embed.FS
