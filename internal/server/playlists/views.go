package playlists

import (
	"embed"

	"github.com/paulosergioamorim/networking-quic-go/internal/server/shared"
)

//go:embed templates
var templateFS embed.FS

var views = shared.NewViews(templateFS)
