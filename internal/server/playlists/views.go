package playlists

import (
	"embed"

	"github.com/paulosergioamorim/networking-quic-go/internal/web"
)

//go:embed templates
var templateFS embed.FS

var views = web.NewViews(templateFS)
