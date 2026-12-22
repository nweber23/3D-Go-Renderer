// Package models embeds the small default assets so the binary runs from any
// directory.
package models

import "embed"

//go:embed 42.obj 42.mtl default_texture.png
var FS embed.FS
