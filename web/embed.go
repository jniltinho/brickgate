// Package web embeds the built single-page application (frontend → web/dist).
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var files embed.FS

// Messages is the catalog of the messages of the server in a language, which the build of the console writes.
func Messages(language string) ([]byte, error) {
	return fs.ReadFile(files, "dist/messages."+language+".json")
}

// Assets returns the built SPA files.
func Assets() fs.FS {
	f, err := fs.Sub(files, "dist")
	if err != nil {
		panic(err)
	}
	return f
}
