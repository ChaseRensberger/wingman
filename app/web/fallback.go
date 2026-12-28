//go:build !webdist

package web

import "embed"

//go:embed fallback
var Assets embed.FS

const Root = "fallback"
