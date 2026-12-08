package web

import "embed"

// Assets embeds the compiled frontend files into the Go binary.
//
//go:embed index.html app.js
var Assets embed.FS
