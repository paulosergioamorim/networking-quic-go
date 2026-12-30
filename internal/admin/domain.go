// Package admin shows admins every connection and lets them correct the catalog.
package admin

import (
	"github.com/quic-go/quic-go"

	"github.com/paulosergioamorim/networking-quic-go/internal/connections"
)

// Conn is a connection open now. User is empty before a login.
type Conn struct {
	User, Addr string
	Stats      quic.ConnectionStats
}

// Sample is a sample of a connection and the name of its user.
type Sample struct {
	User string
	connections.Sample
}

// Report is what the connections of every user measure and have measured.
type Report struct {
	Conns   []Conn   // by user and address
	History []Sample // newest first
}

// historySize is how many samples a Report has at most.
const historySize = 50
