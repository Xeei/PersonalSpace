// Package webui holds the built frontend, bundled into the binary.
//
// `make build` builds the frontend from web/ into dist/app before compiling Go.
// Without it, the Dashboard serves a page saying the frontend isn't built.
package webui

import (
	"embed"
	"io/fs"
	"testing/fstest"
)

//go:embed all:dist
var dist embed.FS

const notBuilt = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>PersonalSpace</title></head>
<body><p>The frontend isn't built into this binary. Run <code>make build</code>, or <code>make dev-server</code> and <code>make dev-web</code> while developing.</p></body></html>`

// FS returns the built frontend, with index.html at its root.
func FS() fs.FS {
	app, err := fs.Sub(dist, "dist/app")
	if err == nil {
		if _, err := fs.Stat(app, "index.html"); err == nil {
			return app
		}
	}
	return fstest.MapFS{"index.html": {Data: []byte(notBuilt)}}
}
