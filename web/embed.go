package web

import (
	"embed"
	"fmt"
	"io/fs"
)

//go:embed all:dist
var embeddedDist embed.FS

func StaticFS() (fs.FS, error) {
	subFS, err := fs.Sub(embeddedDist, "dist")
	if err != nil {
		return nil, fmt.Errorf("StaticFS: %w", err)
	}
	return subFS, nil
}
