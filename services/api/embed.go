package api

import "embed"

// WebDistFS holds the compiled React frontend assets when built via Dockerfile or npm run build.
//
//go:embed all:webdist
var WebDistFS embed.FS
