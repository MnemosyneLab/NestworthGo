package desktop

import (
	"context"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/pilot"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/assistant"
	"github.com/waltwang/nestworth-go/internal/settings"
	wailsbackup "github.com/waltwang/nestworth-go/internal/wailsapi/continuousbackup"
)

// Integrations are created after acquiring the profile instance lock and
// disposed before releasing it. A blocked startup can own Recovery and Cloud
// without an open business database.
type Integrations struct {
	Recovery      *application.Recovery
	Cloud         *wailsbackup.Service
	MCP           *MCPRuntime
	Mobile        *pilot.MobileAccess
	Assistant     *assistant.Runtime
	Store         *settings.Store
	BeforeRestore func(context.Context) error
}
