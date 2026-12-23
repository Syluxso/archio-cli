// Package bundle holds the protocol examples and language packs that
// ship inside the archio binary.
package bundle

import "embed"

// FS is the embedded examples and packs trees.
//
//go:embed examples packs
var FS embed.FS
