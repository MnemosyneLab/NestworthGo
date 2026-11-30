package desktop

import (
	"errors"
	"image"
	"image/color"
	"io"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"github.com/skip2/go-qrcode"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/mobileapi"
)

// Only the shared server owns connection validation, tokens, credential
// persistence and listeners; this card owns an unsubmitted desktop draft.
type mobileAccessService interface {
	Status() mobileapi.Status
	Configure(mobileapi.Config) (mobileapi.Status, error)
	GenerateToken() (string, error)
}

type mobileSettingsAction uint8

const (
	mobileRead mobileSettingsAction = iota
	mobileApply
	mobileGenerate
	mobileOpen
)

type mobileSettingsResult struct {
	action mobileSettingsAction
	status mobileapi.Status
	token  string
}

type settingsMobile struct {
	service                         mobileAccessService
	status                          mobileapi.Status
	loaded, active, visible, copied bool
	enabled                         widget.Bool
	listen, token                   ui.TextField
	show, generate, apply, discard  widget.Clickable
	open, copyAddress               widget.Clickable
	request                         <-chan historyResult[mobileSettingsResult]
	problem, notice                 i18n.MessageID
	qr                              [][]bool
}

func (m *settingsMobile) busy() bool { return m.request != nil }

// Tab leaves the selected Mobile tab for the first interactive panel control;
// Shift+Tab returns directly to that tab, as for the Market settings panel.
func (m *settingsMobile) moveFocus(gtx layout.Context, tab *widget.Clickable) {
	if !m.loaded || m.busy() || m.service == nil {
		return
	}
	for _, move := range []struct {
		from, to event.Tag
		modifier key.Modifiers
	}{
		{tab, &m.enabled, 0},
		{&m.enabled, tab, key.ModShift},
	} {
		for {
			e, ok := gtx.Event(key.Filter{Focus: move.from, Name: key.NameTab, Required: move.modifier})
			if !ok {
				break
			}
			if e.(key.Event).State == key.Press {
				gtx.Execute(key.FocusCmd{Tag: move.to})
			}
		}
	}
}

func (m *settingsMobile) leave() {
	m.active, m.visible, m.copied = false, false, false
	m.token.Editor.Mask = '•'
}

func (m *settingsMobile) config() mobileapi.Config {
	return mobileapi.Config{Enabled: m.enabled.Value, Listen: strings.TrimSpace(m.listen.Text()), Token: m.token.Text()}
}

func (m *settingsMobile) loadDraft(config mobileapi.Config) {
	m.enabled.Value = config.Enabled
	m.listen.Editor.SetText(config.Listen)
	m.token.Editor.SetText(config.Token)
	m.visible = false
	m.token.Editor.Mask = '•'
}

func (m *settingsMobile) discardDraft() {
	m.loadDraft(m.status.Config)
	m.problem, m.notice = i18n.NoMessage, i18n.NoMessage
}

func (m *settingsMobile) start(prefs *preferenceState, action mobileSettingsAction, run func() (mobileSettingsResult, error)) {
	if m.busy() {
		return
	}
	m.problem, m.notice, m.copied = i18n.NoMessage, i18n.NoMessage, false
	m.request = runHistoryRead(&prefs.workers, prefs.invalidate, func() (mobileSettingsResult, error) {
		result, err := run()
		result.action = action
		return result, err
	})
}

func (m *settingsMobile) update() {
	select {
	case response := <-m.request:
		m.request = nil
		result := response.value
		if result.action == mobileRead || result.action == mobileApply {
			previousURL := m.status.URL
			m.status = result.status
			if m.status.Running && (m.qr == nil || previousURL != m.status.URL) {
				m.qr = mobileAddressQR(m.status.URL)
			} else if !m.status.Running {
				m.qr = nil
			}
			m.loaded = true
		}
		if response.err != nil {
			var de *domain.Error
			switch {
			case result.action == mobileOpen:
				m.problem = i18n.MobileOpenFailed
			case errors.As(response.err, &de) && de.Field == "listen":
				m.problem = i18n.MobileInvalidListen
			case errors.As(response.err, &de) && de.Field == "token":
				m.problem = i18n.MobileInvalidToken
			default:
				m.problem = i18n.MobileRequestFailed
			}
			return
		}
		switch result.action {
		case mobileRead:
			m.loadDraft(m.status.Config)
		case mobileApply:
			m.loadDraft(m.status.Config)
			m.notice = i18n.MobileSaved
		case mobileGenerate:
			m.token.Editor.SetText(result.token)
			m.visible = m.active
		}
	default:
	}
}

func mobileConnectionProblem(status string) i18n.MessageID {
	switch status {
	case "":
		return i18n.NoMessage
	case "port_in_use":
		return i18n.MobilePortInUse
	case "listener_unavailable":
		return i18n.MobileListenerUnavailable
	case "configuration_reset":
		return i18n.MobileConfigurationReset
	case "invalid_configuration":
		return i18n.MobileInvalidConfiguration
	default:
		return i18n.MobileRequestFailed
	}
}

func (m *settingsMobile) card(gtx layout.Context, view ui.View, prefs *preferenceState) layout.Dimensions {
	m.active = true
	m.update()
	l := view.Language
	return settingsParityCard(gtx, view, l.Text(i18n.MobileAccessTitle), func(gtx layout.Context, view ui.View) layout.Dimensions {
		if m.service == nil {
			return view.Message(l.Text(i18n.MobileUnavailable), view.Colors.SecondaryInk)(gtx)
		}
		if !m.loaded {
			if !m.busy() {
				m.listen, m.token = ui.NewTextField(true), ui.NewTextField(true)
				m.token.Editor.MaxLen = 64
				m.start(prefs, mobileRead, func() (mobileSettingsResult, error) {
					return mobileSettingsResult{status: m.service.Status()}, nil
				})
			}
			return view.Message(l.Text(i18n.SettingsLoading), view.Colors.SecondaryInk)(gtx)
		}
		rows := []ui.ColumnChild{ui.Rigid(view.Message(l.Text(i18n.MobileSetupHelp), view.Colors.SecondaryInk)),
			ui.Rigid(func(gtx layout.Context) layout.Dimensions {
				return m.form(gtx, view, prefs)
			}),
		}
		if problem := mobileConnectionProblem(m.status.Error); problem != i18n.NoMessage {
			rows = append(rows, ui.Rigid(view.Message(l.Text(problem), view.Colors.ErrorInk)))
		}
		if m.problem != i18n.NoMessage && m.problem != i18n.MobileInvalidListen && m.problem != i18n.MobileInvalidToken {
			rows = append(rows, ui.Rigid(view.Message(l.Text(m.problem), view.Colors.ErrorInk)))
		}
		if m.notice != i18n.NoMessage {
			rows = append(rows, ui.Rigid(view.Message(l.Text(m.notice), view.Colors.Success)))
		}
		label, ink := i18n.MobileStopped, view.Colors.SecondaryInk
		if m.status.Running {
			label, ink = i18n.MobileRunning, view.Colors.Success
		}
		rows = append(rows, ui.Rigid(view.Body(ui.TextLabel, l.Text(label), ink)))
		if m.status.Running {
			rows = append(rows, ui.Rigid(func(gtx layout.Context) layout.Dimensions { return m.pairing(gtx, view, prefs) }))
		}
		rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.MobileConnectionHelp), view.Colors.SecondaryInk)))
		return (ui.Column{Gap: ui.Space12}).Layout(gtx, rows...)
	})
}

func (m *settingsMobile) form(gtx layout.Context, view ui.View, prefs *preferenceState) layout.Dimensions {
	l := view.Language
	gtx = ui.LimitWidth(gtx, 520)
	if prefs.busy || m.busy() {
		gtx = gtx.Disabled()
	}
	fieldProblem := func(id i18n.MessageID, previous string) func(string) string {
		return func(value string) string {
			if m.problem == id {
				// Resolve a corrected field in this layout pass. Removing the
				// error after layout would move Apply on the next pointer press.
				if value != previous {
					m.problem = i18n.NoMessage
					return ""
				}
				return l.Text(id)
			}
			return ""
		}
	}
	return (ui.Column{Gap: ui.Space12}).Layout(gtx,
		ui.Rigid(view.Checkbox(&m.enabled, l.Text(i18n.MobileEnabled))),
		ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			before := m.listen.Text()
			return m.listen.Layout(gtx, view, ui.FieldOptions{Label: i18n.MobileListen, Help: i18n.MobileListenHelp, Disabled: !gtx.Enabled(), Problem: fieldProblem(i18n.MobileInvalidListen, before)})
		}),
		ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			before := m.token.Text()
			m.token.Editor.Mask = '•'
			if m.visible {
				m.token.Editor.Mask = 0
			}
			return m.token.Layout(gtx, view, ui.FieldOptions{Label: i18n.MobileToken, Disabled: !gtx.Enabled(), Problem: fieldProblem(i18n.MobileInvalidToken, before)})
		}),
		ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			if m.show.Clicked(gtx) {
				m.visible = !m.visible
				gtx.Execute(op.InvalidateCmd{})
			}
			if m.generate.Clicked(gtx) {
				m.start(prefs, mobileGenerate, func() (mobileSettingsResult, error) {
					token, err := m.service.GenerateToken()
					return mobileSettingsResult{token: token}, err
				})
				gtx = gtx.Disabled()
			}
			show := i18n.MobileShowToken
			if m.visible {
				show = i18n.MobileHideToken
			}
			return (ui.Wrap{Gap: ui.Space8}).Layout(gtx, 2, func(gtx layout.Context, i int) layout.Dimensions {
				if i == 0 {
					return view.ButtonOf(&m.show, ui.ButtonSpec{Variant: ui.ButtonOutline, Title: l.Text(show), Toggle: true, Selected: m.visible})(gtx)
				}
				return view.ButtonOf(&m.generate, ui.ButtonSpec{Variant: ui.ButtonOutline, Title: l.Text(i18n.MobileGenerateToken)})(gtx)
			})
		}),
		ui.Rigid(view.Body(ui.TextCaption, l.Text(i18n.MobileTokenHelp), view.Colors.SecondaryInk)),
		ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			if m.busy() {
				gtx = gtx.Disabled()
			}
			if m.apply.Clicked(gtx) {
				config := m.config()
				m.start(prefs, mobileApply, func() (mobileSettingsResult, error) {
					status, err := m.service.Configure(config)
					return mobileSettingsResult{status: status}, err
				})
				gtx = gtx.Disabled()
			}
			if m.discard.Clicked(gtx) {
				m.discardDraft()
				gtx.Execute(op.InvalidateCmd{})
			}
			return (ui.Wrap{Gap: ui.Space8}).Layout(gtx, 2, func(gtx layout.Context, i int) layout.Dimensions {
				if i == 0 {
					return view.Button(&m.apply, l.Text(i18n.MobileApply))(gtx)
				}
				if m.config() == m.status.Config {
					gtx = gtx.Disabled()
				}
				return view.ButtonOf(&m.discard, ui.ButtonSpec{Variant: ui.ButtonOutline, Title: l.Text(i18n.MobileDiscardDraft)})(gtx)
			})
		}),
	)
}

// Pairing never includes the token in the address, QR, clipboard, or opener.
func (m *settingsMobile) pairing(gtx layout.Context, view ui.View, prefs *preferenceState) layout.Dimensions {
	l, address := view.Language, m.status.URL
	return (ui.Column{Gap: ui.Space8}).Layout(gtx,
		ui.Rigid(view.Message(address, view.Colors.Ink)),
		ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			if m.busy() || prefs.busy {
				gtx = gtx.Disabled()
			}
			if m.open.Clicked(gtx) {
				m.start(prefs, mobileOpen, func() (mobileSettingsResult, error) {
					return mobileSettingsResult{}, openNativeURL(address)
				})
			}
			if m.copyAddress.Clicked(gtx) {
				gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(address))})
				m.copied = true
			}
			copyLabel := i18n.MobileCopyAddress
			if m.copied {
				copyLabel = i18n.MobileAddressCopied
			}
			return (ui.Wrap{Gap: ui.Space8}).Layout(gtx, 2, func(gtx layout.Context, i int) layout.Dimensions {
				if i == 0 {
					return view.ButtonOf(&m.open, ui.ButtonSpec{Variant: ui.ButtonLink, Title: l.Text(i18n.MobileConnectionQR)})(gtx)
				}
				return view.ButtonOf(&m.copyAddress, ui.ButtonSpec{Variant: ui.ButtonOutline, Title: l.Text(copyLabel)})(gtx)
			})
		}),
		ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layoutMobileQR(gtx, m.qr, l.Text(i18n.MobileConnectionQR))
			})
		}),
		ui.Rigid(view.Body(ui.TextCaption, l.Text(i18n.MobileConnectionQRHelp), view.Colors.SecondaryInk)),
	)
}

func mobileAddressQR(address string) [][]bool {
	code, err := qrcode.New(address, qrcode.Medium)
	if err != nil {
		return nil
	}
	// The encoder includes the four-module quiet zone by default.
	return code.Bitmap()
}

func layoutMobileQR(gtx layout.Context, bitmap [][]bool, title string) layout.Dimensions {
	if len(bitmap) == 0 {
		return layout.Dimensions{}
	}
	// Whole physical pixels per module preserve scan readability, including in
	// dark mode. The QR uses conventional black on white, never theme ink.
	maxSize := min(gtx.Dp(192), gtx.Constraints.Max.X, gtx.Constraints.Max.Y)
	module := maxSize / len(bitmap)
	if module < 1 {
		return layout.Dimensions{}
	}
	size := image.Pt(module*len(bitmap), module*len(bitmap))
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	semantic.DescriptionOp(title).Add(gtx.Ops)
	paint.FillShape(gtx.Ops, color.NRGBA{R: 255, G: 255, B: 255, A: 255}, clip.Rect{Max: size}.Op())
	for y, row := range bitmap {
		for x, dark := range row {
			if dark {
				bounds := image.Rect(x*module, y*module, (x+1)*module, (y+1)*module)
				paint.FillShape(gtx.Ops, color.NRGBA{A: 255}, clip.Rect(bounds).Op())
			}
		}
	}
	return layout.Dimensions{Size: size}
}
