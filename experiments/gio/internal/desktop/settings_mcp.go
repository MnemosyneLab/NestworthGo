package desktop

import (
	"image"
	"io"
	"strings"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/mcpserver"
)

// Management is desktop-only, not a tool in the local agent's tool set.
type mcpManagement interface {
	Status() mcpserver.Status
	Enable(string) (mcpserver.Status, error)
	Disable() (mcpserver.Status, error)
	Connection() (mcpserver.Connection, error)
	RecentOperations() ([]mcpserver.OperationSummary, error)
}

type mcpAction uint8

const mcpPollInterval = 5 * time.Second
const mcpStatusActionWidth = 310

const (
	mcpPoll mcpAction = iota
	mcpEnable
	mcpDisable
	mcpReveal
)

type mcpSettingsResponse struct {
	action        mcpAction
	generation    uint64
	status        mcpserver.Status
	operations    []mcpserver.OperationSummary
	operationsErr error
	connection    string
}

type settingsMCP struct {
	server mcpManagement

	loaded                   bool
	status                   mcpserver.Status
	mode                     string // local permission draft, never applied by selecting it
	request                  <-chan historyResult[mcpSettingsResponse]
	action                   mcpAction
	nextPoll                 time.Time
	operations               []mcpserver.OperationSummary
	operationsErr, actionErr bool

	generation                                                    uint64 // prevents a delayed reveal from returning to a retired panel
	connection                                                    ui.TextField
	copied, details                                               bool
	focus                                                         event.Tag
	permission                                                    ui.Select
	enable, disable, apply, reveal, hide, copyConfig, showDetails widget.Clickable
}

func (m *settingsMCP) busy() bool { return m.request != nil && m.action != mcpPoll }

func (m *settingsMCP) firstFocus() event.Tag {
	if !m.loaded || m.request != nil {
		return nil
	}
	if m.status.Running {
		return &m.reveal
	}
	return &m.enable
}

func (m *settingsMCP) clearConnection() {
	m.generation++
	m.connection = ui.NewTextField(false)
	m.copied = false
}

func (m *settingsMCP) leave() {
	// Displayed bearer credentials are transient and never part of a visit or
	// preference draft. A completion arriving after departure cannot reveal them.
	m.clearConnection()
	m.details = false
	m.focus = nil
	m.nextPoll = time.Time{}
}

func (m *settingsMCP) selectedMode() string {
	if m.mode != "" {
		return m.mode
	}
	if m.status.Mode == mcpserver.ReadWrite {
		return mcpserver.ReadWrite
	}
	return mcpserver.ReadOnly
}

func (m *settingsMCP) begin(prefs *preferenceState, action mcpAction) {
	if m.server == nil || m.request != nil {
		return
	}
	if action != mcpPoll {
		m.clearConnection()
		m.actionErr = false
	}
	server, mode, generation := m.server, m.selectedMode(), m.generation
	m.action = action
	m.request = runHistoryRead(&prefs.workers, prefs.invalidate, func() (mcpSettingsResponse, error) {
		answer := mcpSettingsResponse{action: action, generation: generation}
		var err error
		switch action {
		case mcpEnable:
			_, err = server.Enable(mode)
		case mcpDisable:
			_, err = server.Disable()
		case mcpReveal:
			var result mcpserver.Connection
			result, err = server.Connection()
			if err == nil {
				answer.connection = result.JSON
			}
		}
		// Preserve the actual runtime state after a failed Enable/Disable.
		// An operation receipt read failure must not hide management controls.
		answer.status = server.Status()
		answer.operations, answer.operationsErr = server.RecentOperations()
		return answer, err
	})
}

func (m *settingsMCP) update() {
	select {
	case result := <-m.request:
		m.request = nil
		answer := result.value
		active := answer.generation == m.generation
		replaced := !answer.status.Running || m.status.Mode != answer.status.Mode || m.status.Endpoint != answer.status.Endpoint || m.status.InstanceID != answer.status.InstanceID
		if replaced {
			m.clearConnection()
			// The generation check for a reveal is made against the unchanged
			// listener. If the runtime was replaced, require a fresh reveal.
		}
		m.status, m.loaded = answer.status, true
		m.operations, m.operationsErr = answer.operations, answer.operationsErr != nil
		if answer.action != mcpPoll {
			m.actionErr = result.err != nil
		}
		if result.err == nil && active {
			switch answer.action {
			case mcpReveal:
				if m.status.Running && !replaced {
					m.connection.Editor.SetText(answer.connection)
					m.focus = &m.connection.Editor
				}
			case mcpEnable:
				m.focus = &m.reveal
			case mcpDisable:
				m.focus = &m.enable
			}
		}
	default:
	}
}

func (m *settingsMCP) card(gtx layout.Context, view ui.View, prefs *preferenceState) layout.Dimensions {
	if m.server == nil {
		return view.Message(view.Language.Text(i18n.MCPDatabaseUnavailable), view.Colors.SecondaryInk)(gtx)
	}
	m.update()
	if m.request == nil && (!m.loaded || !gtx.Now.Before(m.nextPoll)) {
		m.nextPoll = gtx.Now.Add(mcpPollInterval)
		m.begin(prefs, mcpPoll)
	}
	if m.nextPoll.After(gtx.Now) {
		gtx.Execute(op.InvalidateCmd{At: m.nextPoll})
	}
	enabled := gtx.Enabled() && !prefs.busy && m.request == nil
	if enabled && m.focus != nil {
		gtx.Execute(key.FocusCmd{Tag: m.focus})
		m.focus = nil
	}
	l := view.Language
	if enabled && m.loaded {
		switch {
		case !m.status.Running && m.enable.Clicked(gtx):
			m.begin(prefs, mcpEnable)
		case m.status.Running && m.selectedMode() != m.status.Mode && m.apply.Clicked(gtx):
			m.begin(prefs, mcpEnable)
		case m.status.Running && m.disable.Clicked(gtx):
			m.begin(prefs, mcpDisable)
		case m.status.Running && m.reveal.Clicked(gtx):
			m.begin(prefs, mcpReveal)
		case m.status.Running && m.showDetails.Clicked(gtx):
			m.details = !m.details
		case m.connection.Text() != "" && m.hide.Clicked(gtx):
			m.clearConnection()
			gtx.Execute(key.FocusCmd{Tag: &m.reveal})
		case m.connection.Text() != "" && m.copyConfig.Clicked(gtx):
			gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(m.connection.Text()))})
			m.copied = true
		}
	}
	enabled = enabled && m.request == nil
	children := []mcpSettingsRow{
		func(gtx layout.Context, view ui.View) layout.Dimensions {
			return view.Body(ui.TextHeading, l.Text(i18n.MCPTitle), view.Colors.Ink)(gtx)
		},
		mcpText(i18n.MCPDescription),
	}
	if !m.loaded {
		children = append(children, mcpText(i18n.MCPLoading))
	} else {
		children = append(children,
			func(gtx layout.Context, view ui.View) layout.Dimensions {
				return m.localConnection(gtx, view, enabled)
			})
		if problem := mcpStatusError(m.status.Error); problem != i18n.NoMessage {
			children = append(children, mcpError(problem))
		} else if m.actionErr {
			children = append(children, mcpError(i18n.SettingsSaveError))
		}
		children = append(children,
			func(gtx layout.Context, view ui.View) layout.Dimensions {
				return m.permissionCard(gtx, view, enabled)
			})
		if m.status.Running && m.connection.Text() != "" {
			children = append(children, func(gtx layout.Context, view ui.View) layout.Dimensions {
				return m.connectionCard(gtx, view, enabled)
			})
		}
		children = append(children, m.operationsCard)
		if m.status.Running {
			children = append(children,
				mcpText(i18n.MCPKeepOpen),
				mcpButton(&m.disable, i18n.MCPDisable, ui.ButtonOutline, enabled))
		}
	}
	return mcpStack(gtx, view, children...)
}

type mcpSettingsRow func(layout.Context, ui.View) layout.Dimensions

// Use the page's scrolling container, not an inner scrolling card. Keep every
// popover anchor relative to the actual position of its row at compact sizes.
func mcpStack(gtx layout.Context, view ui.View, rows ...mcpSettingsRow) layout.Dimensions {
	width, y := gtx.Constraints.Max.X, 0
	for i, row := range rows {
		if i != 0 {
			y += gtx.Dp(ui.Space8)
		}
		dims := ui.Place(gtx, view, image.Pt(0, y), width, row)
		y += dims.Size.Y
	}
	return layout.Dimensions{Size: image.Pt(width, y)}
}

func mcpText(id i18n.MessageID) mcpSettingsRow {
	return func(gtx layout.Context, view ui.View) layout.Dimensions {
		return view.Message(view.Language.Text(id), view.Colors.SecondaryInk)(gtx)
	}
}

func mcpError(id i18n.MessageID) mcpSettingsRow {
	return func(gtx layout.Context, view ui.View) layout.Dimensions {
		return view.Message(view.Language.Text(id), view.Colors.ErrorInk)(gtx)
	}
}

func mcpButton(button *widget.Clickable, id i18n.MessageID, variant ui.ButtonVariant, enabled bool) mcpSettingsRow {
	return func(gtx layout.Context, view ui.View) layout.Dimensions {
		if !enabled {
			gtx = gtx.Disabled()
		}
		gtx.Constraints.Min.X = 0
		return view.ButtonOf(button, ui.ButtonSpec{Title: view.Language.Text(id), Variant: variant})(gtx)
	}
}

func (m *settingsMCP) localConnection(gtx layout.Context, view ui.View, enabled bool) layout.Dimensions {
	l := view.Language
	if !m.status.Running && ui.WidthAtLeast(gtx, gtx.Constraints.Max.X, 580) {
		return view.Card(gtx, func(g layout.Context) layout.Dimensions {
			return layout.UniformInset(16).Layout(g, func(g layout.Context) layout.Dimensions {
				if g.Constraints.Max.X < g.Dp(mcpStatusActionWidth) {
					return mcpStack(g, view, mcpText(i18n.MCPLocalConnection), mcpText(i18n.MCPStopped), mcpButton(&m.enable, i18n.MCPEnable, ui.ButtonPrimary, enabled))
				}
				return layout.Flex{Alignment: layout.Middle, Gap: g.Dp(12)}.Layout(g,
					layout.Flexed(1, func(g layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical, Gap: g.Dp(4)}.Layout(g, layout.Rigid(view.Body(ui.TextHeading, l.Text(i18n.MCPLocalConnection), view.Colors.Ink)), layout.Rigid(view.Message(l.Text(i18n.MCPStopped), view.Colors.SecondaryInk)))
					}),
					layout.Rigid(func(g layout.Context) layout.Dimensions {
						return mcpButton(&m.enable, i18n.MCPEnable, ui.ButtonPrimary, enabled)(g, view)
					}))
			})
		})
	}
	return settingsParityCard(gtx, view, l.Text(i18n.MCPLocalConnection), func(gtx layout.Context, view ui.View) layout.Dimensions {
		if !m.status.Running {
			return mcpStack(gtx, view, mcpText(i18n.MCPStopped), mcpButton(&m.enable, i18n.MCPEnable, ui.ButtonPrimary, enabled))
		}
		rows := []mcpSettingsRow{
			func(gtx layout.Context, view ui.View) layout.Dimensions {
				return view.Message(l.Text(i18n.MCPRunning), view.Colors.Success)(gtx)
			},
			mcpButton(&m.reveal, i18n.MCPShowConnection, ui.ButtonPrimary, enabled),
			mcpText(i18n.MCPEndpoint),
			func(gtx layout.Context, view ui.View) layout.Dimensions {
				return view.Message(m.status.Endpoint, view.Colors.Ink)(gtx)
			},
			mcpButton(&m.showDetails, i18n.MCPConnectionDetails, ui.ButtonGhost, enabled),
		}
		if m.details {
			rows = append(rows, mcpText(i18n.MCPInstance),
				func(gtx layout.Context, view ui.View) layout.Dimensions {
					return view.Message(m.status.InstanceID, view.Colors.Ink)(gtx)
				})
		}
		return mcpStack(gtx, view, rows...)
	})
}

func (m *settingsMCP) permissionCard(gtx layout.Context, view ui.View, enabled bool) layout.Dimensions {
	l := view.Language
	return settingsParityCard(gtx, view, l.Text(i18n.MCPPermission), func(gtx layout.Context, view ui.View) layout.Dimensions {
		selected := m.selectedMode()
		previous := event.Tag(&m.enable)
		if m.status.Running {
			previous = &m.showDetails
		}
		rows := []mcpSettingsRow{
			func(gtx layout.Context, view ui.View) layout.Dimensions {
				items := []ui.Choice{
					{ID: mcpserver.ReadOnly, Label: l.Text(i18n.MCPReadOnly)},
					{ID: mcpserver.ReadWrite, Label: l.Text(i18n.MCPReadWrite)},
				}
				field := ui.PickerField{Label: i18n.MCPPermission, HideLabel: true, Origin: view.Origin, Disabled: !enabled, Previous: previous}
				if m.status.Running && selected != m.status.Mode {
					field.Next = &m.apply
				}
				m.permission.Layout(ui.LimitWidth(gtx, 520), view, field, ui.SelectOptions{Items: items}, selected, func(mode string) {
					m.mode = mode
					gtx.Execute(op.InvalidateCmd{})
				})
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.ControlDefault))}
			},
		}
		if selected == mcpserver.ReadWrite {
			rows = append(rows, mcpText(i18n.MCPWriteHelp))
		} else {
			rows = append(rows, mcpText(i18n.MCPReadHelp))
		}
		if m.status.Running && selected != m.status.Mode {
			rows = append(rows, mcpText(i18n.MCPPermissionChangeHelp),
				mcpButton(&m.apply, i18n.MCPApply, ui.ButtonPrimary, enabled))
		}
		return mcpStack(gtx, view, rows...)
	})
}

func (m *settingsMCP) connectionCard(gtx layout.Context, view ui.View, enabled bool) layout.Dimensions {
	l := view.Language
	return settingsParityCard(gtx, view, l.Text(i18n.MCPConnectionLabel), func(gtx layout.Context, view ui.View) layout.Dimensions {
		copyLabel := i18n.MCPCopy
		if m.copied {
			copyLabel = i18n.MCPCopied
		}
		return mcpStack(gtx, view,
			func(gtx layout.Context, view ui.View) layout.Dimensions {
				return m.connection.Layout(gtx, view, ui.FieldOptions{ReadOnly: true, AccessibleName: l.Text(i18n.MCPConnectionLabel), Disabled: !enabled})
			},
			mcpText(i18n.MCPSecretHelp),
			mcpButton(&m.copyConfig, copyLabel, ui.ButtonOutline, enabled),
			mcpButton(&m.hide, i18n.MCPHide, ui.ButtonGhost, enabled))
	})
}

func (m *settingsMCP) operationsCard(gtx layout.Context, view ui.View) layout.Dimensions {
	return settingsParityCard(gtx, view, view.Language.Text(i18n.MCPRecent), func(gtx layout.Context, view ui.View) layout.Dimensions {
		if m.operationsErr {
			return mcpError(i18n.SettingsLoadError)(gtx, view)
		}
		if len(m.operations) == 0 {
			return mcpText(i18n.MCPNoOperations)(gtx, view)
		}
		rows := make([]mcpSettingsRow, 0, len(m.operations))
		for _, operation := range m.operations {
			rows = append(rows, func(gtx layout.Context, view ui.View) layout.Dimensions {
				return view.Surface(gtx, ui.SurfaceSpec{Fill: view.Colors.PageBackground}, func(gtx layout.Context) layout.Dimensions {
					return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(4)}.Layout(gtx,
							layout.Rigid(view.Body(ui.TextLabel, operation.Tool, view.Colors.Ink)),
							layout.Rigid(view.Body(ui.TextBody, view.Language.Text(mcpOperationStatus(operation.Status)), view.Colors.SecondaryInk)),
							layout.Rigid(view.Body(ui.TextCaption, operation.CreatedAt+" · "+operation.ID, view.Colors.SecondaryInk)))
					})
				})
			})
		}
		return mcpStack(gtx, view, rows...)
	})
}

func mcpStatusError(code string) i18n.MessageID {
	switch code {
	case "":
		return i18n.NoMessage
	case "configuration_unavailable":
		return i18n.MCPConfigurationUnavailable
	case "invalid_configuration":
		return i18n.MCPInvalidConfiguration
	case "port_unavailable":
		return i18n.MCPPortUnavailable
	case "database_unavailable":
		return i18n.MCPDatabaseUnavailable
	default:
		return i18n.MCPServerStopped
	}
}

func mcpOperationStatus(status string) i18n.MessageID {
	switch status {
	case "succeeded":
		return i18n.MCPOperationSucceeded
	case "failed":
		return i18n.MCPOperationFailed
	case "pending":
		return i18n.MCPOperationPending
	default:
		return i18n.MCPOperationUnknown
	}
}
