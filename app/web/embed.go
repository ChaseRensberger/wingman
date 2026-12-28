//go:build webdist

package web

import "embed"

//go:embed all:dist
var Assets embed.FS

const Root = "dist"
