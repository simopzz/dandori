package web

import (
	"encoding/binary"
	"fmt"
)

// Picture's size is in the file's own pixels, for the browser to keep its place as
// it loads.
type Picture struct {
	Path, Width, Height string
}

// PictureOf reads the size of the WebP at `path` under /static/. It panics on one that
// isn't there or has no VP8X header, which every screenshot by Playwright has.
func PictureOf(path string) Picture {
	webp, err := static.ReadFile("static/" + path)
	if err != nil {
		panic(err)
	}
	if len(webp) < 30 || string(webp[12:16]) != "VP8X" {
		panic(path + " is no WebP with a VP8X header")
	}
	// Each is 24 bits, less one, after the header's flags.
	size := func(offset int) string {
		return fmt.Sprint(binary.LittleEndian.Uint32(append(webp[offset:offset+3:offset+3], 0)) + 1)
	}
	return Picture{Path: "/static/" + path, Width: size(24), Height: size(27)}
}
