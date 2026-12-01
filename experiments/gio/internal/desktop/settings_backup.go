package desktop

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/settings"
	"github.com/waltwang/nestworth-go/internal/wailsapi/apierror"
	dataapi "github.com/waltwang/nestworth-go/internal/wailsapi/data"
	"github.com/waltwang/nestworth-go/internal/wailsapi/native"
	recoveryapi "github.com/waltwang/nestworth-go/internal/wailsapi/recovery"
)

type restoreMode uint8

const (
	restoreNormal restoreMode = iota
	restoreOnboarding
	restoreBlocked
	restoreCloud
	restoreCloudBlocked
)

type backupAction uint8

const (
	backupCreate backupAction = iota + 1
	backupExport
	backupInspect
)

type backupActionResult struct {
	cancelled bool
	fileName  string
	preview   recoveryapi.RestorePreviewDTO
}

type backupRefreshGate func()

func (g backupRefreshGate) CancelAllAndWait() { g() }

// settingsBackup owns presentation only. The same file-selection and export
// adapters and application Recovery used by Wails own all file and ledger I/O.
type settingsBackup struct {
	service          *application.Service
	recovery         *application.Recovery
	store            *settings.Store
	dialogs          func(i18n.Language) native.Dialogs
	refresh          native.RefreshGate
	refreshFactory   func() native.RefreshGate
	invalidate, quit func()
	workers          sync.WaitGroup

	createButton, exportButton, restoreButton, retryStatus, cancel, confirm widget.Clickable
	status                                                                  *dataapi.BackupStatusDTO
	statusRequest                                                           <-chan historyResult[dataapi.BackupStatusDTO]
	statusProblem                                                           bool
	request                                                                 <-chan historyResult[backupActionResult]
	action                                                                  backupAction
	completed                                                               backupAction
	fileName                                                                string
	problem                                                                 i18n.MessageID
	preview                                                                 *recoveryapi.RestorePreviewDTO
	mode                                                                    restoreMode
	sheet                                                                   analysisSheet
	confirmation                                                            ui.TextField
	acknowledged, chrome, format                                            widget.Bool
	commit                                                                  <-chan historyResult[application.RestoreResult]
	restart                                                                 bool
	returnFocus                                                             bool
	externalRestoreFocus                                                    *widget.Clickable
	onCloudError                                                            func(i18n.MessageID)
	restartFailed                                                           bool
	restartFocus                                                            bool
	closePending, closeDispatched                                           bool
}

func newSettingsBackup(service *application.Service, recovery *application.Recovery, store *settings.Store, invalidate, quit func(), refresh native.RefreshGate) settingsBackup {
	return settingsBackup{
		service: service, recovery: recovery, store: store, refresh: refresh,
		invalidate: invalidate, quit: quit, confirmation: ui.NewTextField(true),
		dialogs: func(l i18n.Language) native.Dialogs { return newNativeDialogs(func() i18n.Language { return l }) },
	}
}

func (b *settingsBackup) available() bool  { return b.recovery != nil }
func (b *settingsBackup) busy() bool       { return b.request != nil || b.preview != nil || b.committing() }
func (b *settingsBackup) committing() bool { return b.commit != nil || b.restart }
func (b *settingsBackup) wait()            { b.workers.Wait() }

// Restore and blocked-startup Quit are frame-owned close intents. Calling a
// driver's close action from layout can destroy the native view/GPU while Gio
// is still waiting for the current FrameEvent.Frame acknowledgement.
func (b *settingsBackup) requestQuit() {
	if !b.closeDispatched {
		b.closePending = true
	}
}

// completeFrame is the sole window-owner boundary for the intent: acknowledge
// the frame and publish all native state before scheduling one normal close.
// The native host must arrange asynchronous closing and continue Event polling.
func (b *settingsBackup) completeFrame(present, publish, after func()) {
	present()
	if publish != nil {
		publish()
	}
	if after != nil {
		after()
	}
	if b.closePending && !b.closeDispatched && b.quit != nil {
		b.closePending, b.closeDispatched = false, true
		b.quit()
	}
}

func (b *settingsBackup) readStatus() {
	if b.service == nil || b.statusRequest != nil {
		return
	}
	b.statusProblem = false
	b.statusRequest = runHistoryRead(&b.workers, b.invalidate, func() (dataapi.BackupStatusDTO, error) {
		return dataapi.NewService(b.service, b.store, nil, nil).LastBackupStatus()
	})
}

func (b *settingsBackup) start(action backupAction, mode restoreMode, language i18n.Language) {
	if b.busy() || !b.available() {
		return
	}
	b.action, b.mode = action, mode
	b.completed, b.problem, b.fileName = 0, i18n.NoMessage, ""
	refresh := b.refresh
	if b.refreshFactory != nil {
		refresh = b.refreshFactory()
	}
	b.request = runHistoryRead(&b.workers, b.invalidate, func() (backupActionResult, error) {
		dialogs := b.dialogs(language)
		switch action {
		case backupCreate:
			r, err := dataapi.NewService(b.service, b.store, dialogs, refresh).CreateBackup()
			return backupActionResult{cancelled: r.Cancelled, fileName: r.FileName}, err
		case backupExport:
			r, err := dataapi.NewService(b.service, b.store, dialogs, refresh).ExportJSON()
			return backupActionResult{cancelled: r.Cancelled, fileName: r.FileName}, err
		case backupInspect:
			r, err := recoveryapi.NewService(b.recovery, dialogs, nil, nil).InspectBackup()
			return backupActionResult{cancelled: r.Cancelled, preview: r}, err
		default:
			return backupActionResult{}, &domain.Error{Code: domain.ErrUnavailable}
		}
	})
}

func backupProblem(err error) i18n.MessageID {
	var d *domain.Error
	var w *apierror.WireError
	var code string
	if errors.As(err, &d) {
		code = string(d.Code)
	}
	if errors.As(err, &w) {
		code = w.Code
	}
	switch domain.ErrorCode(code) {
	case domain.ErrBackupInvalidFormat, domain.ErrBackupMissingMember, domain.ErrBackupChecksumFailed,
		domain.ErrBackupIntegrityFailed, domain.ErrBackupSchemaUnsupported, domain.ErrBackupBusinessInvariant:
		return i18n.BackupInvalid
	case domain.ErrBackupRestoreBusy:
		return i18n.BackupBusy
	case domain.ErrNotFound:
		return i18n.BackupPreviewExpired
	default:
		return i18n.BackupFailed
	}
}
func (b *settingsBackup) update() {
	select {
	case response := <-b.statusRequest:
		b.statusRequest = nil
		if response.err == nil {
			b.status = &response.value
		} else {
			b.statusProblem = true
		}
	default:
	}
	select {
	case response := <-b.request:
		b.request = nil
		b.returnFocus = true
		switch {
		case response.err != nil:
			b.problem = backupProblem(response.err)
		case response.value.cancelled:
		case b.action == backupInspect:
			b.showPreview(response.value.preview, b.mode)
		default:
			b.completed, b.fileName = b.action, response.value.fileName
			if b.action == backupCreate {
				b.readStatus()
			}
		}
	default:
	}
	select {
	case response := <-b.commit:
		b.commit = nil
		if response.value.RestartRequired {
			b.restart = true
			if response.err != nil {
				b.restartFailed = true
				b.restartFocus = true
			} else {
				b.requestQuit()
			}
			return
		}
		// Confirmation consumes a preview on dispatch. A failed attempt must
		// obtain a fresh verified preview rather than replay an old token.
		b.problem = backupProblem(response.err)
		if (b.mode == restoreCloud || b.mode == restoreCloudBlocked) && b.onCloudError != nil {
			b.onCloudError(b.problem)
		}
		b.cancelReview()
	default:
	}
}

func (b *settingsBackup) showPreview(preview recoveryapi.RestorePreviewDTO, mode restoreMode) {
	if preview.Cancelled || preview.Token == "" || b.committing() {
		return
	}
	b.preview, b.mode = &preview, mode
	b.action = backupInspect
	b.sheet = newAnalysisSheet()
	b.sheet.modal = true
	b.sheet.width = 500
	b.acknowledged.Value, b.chrome.Value, b.format.Value = false, false, false
	b.confirmation.Editor.SetText("")
	b.problem = i18n.NoMessage
	b.returnFocus = false
	b.invalidate()
}
func (b *settingsBackup) cancelReview() {
	if b.preview != nil {
		token := b.preview.Token
		b.workers.Go(func() { b.recovery.DiscardPreview(token) })
	}
	b.preview = nil
	b.confirmation.Editor.SetText("")
	b.returnFocus = true
	b.invalidate()
}
func (b *settingsBackup) ready() bool {
	return b.preview != nil && application.RestoreConfirmed(b.acknowledged.Value, b.confirmation.Text()) && !b.committing()
}
func (b *settingsBackup) confirmRestore() {
	if !b.ready() {
		return
	}
	options := b.mode == restoreNormal || b.mode == restoreOnboarding
	input := application.RestoreConfirmInput{Token: b.preview.Token, Confirmation: b.confirmation.Text(), Acknowledged: b.acknowledged.Value,
		RestoreChrome: options && b.chrome.Value, RestoreFormat: options && b.format.Value}
	refresh := b.refresh
	if b.refreshFactory != nil {
		refresh = b.refreshFactory()
	}
	b.commit = runHistoryRead(&b.workers, b.invalidate, func() (application.RestoreResult, error) {
		// A restore once confirmed must settle even if the window is closed.
		if refresh != nil {
			refresh.CancelAllAndWait()
		}
		return b.recovery.ConfirmRestore(context.Background(), input)
	})
}
func (b *settingsBackup) focus(gtx layout.Context) {
	if !b.returnFocus || !gtx.Enabled() {
		return
	}
	b.returnFocus = false
	target := &b.restoreButton
	if b.externalRestoreFocus != nil {
		target, b.externalRestoreFocus = b.externalRestoreFocus, nil
		gtx.Execute(key.FocusCmd{Tag: target})
		return
	}
	switch b.action {
	case backupCreate:
		target = &b.createButton
	case backupExport:
		target = &b.exportButton
	}
	gtx.Execute(key.FocusCmd{Tag: target})
}
func (b *settingsBackup) feedback(gtx layout.Context, view ui.View) layout.Dimensions {
	l := view.Language
	if b.request != nil {
		return view.Message(l.Text(i18n.BackupWorking), view.Colors.SecondaryInk)(gtx)
	}
	if b.problem != i18n.NoMessage {
		return view.Message(l.Text(b.problem), view.Colors.ErrorInk)(gtx)
	}
	var label i18n.MessageID
	switch b.completed {
	case backupCreate:
		label = i18n.BackupCreated
	case backupExport:
		label = i18n.BackupExported
	}
	if label != i18n.NoMessage {
		return view.Message(fmt.Sprintf(l.Text(label), b.fileName), view.Colors.Success)(gtx)
	}
	return layout.Dimensions{}
}
func (b *settingsBackup) restoreTrigger(gtx layout.Context, view ui.View, mode restoreMode) layout.Dimensions {
	if !b.available() {
		return layout.Dimensions{}
	}
	b.focus(gtx)
	if b.busy() {
		gtx = gtx.Disabled()
	}
	if b.restoreButton.Clicked(gtx) {
		b.start(backupInspect, mode, view.Language)
	}
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(8)}.Layout(gtx,
		layout.Rigid(view.Button(&b.restoreButton, view.Language.Text(i18n.BackupRestoreAction))),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return b.feedback(gtx, view) }))
}
func (b *settingsBackup) card(gtx layout.Context, view ui.View, prefs *preferenceState) layout.Dimensions {
	if !b.available() {
		return layout.Dimensions{}
	}
	if b.status == nil && !b.statusProblem && !b.committing() {
		b.readStatus()
	}
	b.focus(gtx)
	l := view.Language
	return settingsParityCard(gtx, view, l.Text(i18n.BackupDataTitle), func(gtx layout.Context, view ui.View) layout.Dimensions {
		if b.busy() || prefs.busy {
			gtx = gtx.Disabled()
		}
		if b.createButton.Clicked(gtx) {
			b.start(backupCreate, restoreNormal, l)
		}
		if b.exportButton.Clicked(gtx) {
			b.start(backupExport, restoreNormal, l)
		}
		if b.restoreButton.Clicked(gtx) {
			b.start(backupInspect, restoreNormal, l)
		}
		if b.retryStatus.Clicked(gtx) {
			b.readStatus()
		}
		status := l.Text(i18n.BackupStatusNone)
		if b.status != nil && b.status.Available {
			result := b.status.VerificationResult
			if result == "ok" {
				result = l.Text(i18n.BackupVerified)
			}
			status = fmt.Sprintf(l.Text(i18n.BackupStatusSummary), b.status.BackupFileName, b.status.SchemaVersion, result)
		}
		if b.statusRequest != nil {
			status = l.Text(i18n.BackupWorking)
		}
		if b.statusProblem {
			status = l.Text(i18n.BackupFailed)
		}
		rows := []ui.ColumnChild{
			ui.Rigid(view.Message(l.Text(i18n.BackupDescription), view.Colors.SecondaryInk)),
			ui.Rigid(view.Body(ui.TextLabel, l.Text(i18n.BackupRestoreTitle), view.Colors.Ink)),
			ui.Rigid(view.Message(l.Text(i18n.BackupSensitive), view.Colors.SecondaryInk)),
			ui.Rigid(view.Message(l.Text(i18n.BackupLast)+": "+status, view.Colors.SecondaryInk)),
		}
		if b.statusProblem {
			rows = append(rows, ui.Rigid(view.Button(&b.retryStatus, l.Text(i18n.HistoryRetry))))
		}
		rows = append(rows,
			ui.Rigid(func(g layout.Context) layout.Dimensions {
				actions := []layout.Widget{view.PrimaryButton(&b.createButton, l.Text(i18n.BackupCreateAction)), view.Button(&b.restoreButton, l.Text(i18n.BackupRestoreAction))}
				return ui.Wrap{Gap: ui.Space8}.Layout(g, len(actions), func(g layout.Context, i int) layout.Dimensions { return actions[i](g) })
			}),
			ui.Rigid(view.Body(ui.TextLabel, l.Text(i18n.BackupExportTitle), view.Colors.Ink)),
			ui.Rigid(view.Message(l.Text(i18n.BackupExportDescription), view.Colors.SecondaryInk)),
			ui.Rigid(view.Button(&b.exportButton, l.Text(i18n.BackupExportAction))),
			ui.Rigid(func(gtx layout.Context) layout.Dimensions { return b.feedback(gtx, view) }),
		)
		return (ui.Column{Gap: ui.Space8}).Layout(gtx, rows...)
	})
}

func (b *settingsBackup) layoutReview(gtx layout.Context, view ui.View) {
	if b.preview == nil {
		return
	}
	l := view.Language
	pending := b.committing()
	if b.restartFocus {
		b.restartFocus = false
		gtx.Execute(key.FocusCmd{Tag: &b.cancel})
	}
	if b.restartFailed && b.cancel.Clicked(gtx) {
		b.requestQuit()
	}
	if b.sheet.dismissed(gtx, &b.confirmation.Editor, &b.acknowledged, &b.chrome, &b.format, &b.cancel, &b.confirm) && !pending {
		b.cancelReview()
		return
	}
	if b.cancel.Clicked(gtx) && !pending {
		b.cancelReview()
		return
	}
	if b.confirm.Clicked(gtx) && b.ready() {
		b.confirmRestore()
		pending = true
	}
	p := b.preview
	title, description, ack, confirm := i18n.BackupReplaceTitle, i18n.BackupReplaceDescription, i18n.BackupAcknowledge, i18n.BackupReplaceConfirm
	if b.mode == restoreOnboarding {
		title, description, ack, confirm = i18n.BackupOnboardingTitle, i18n.BackupOnboardingDescription, i18n.BackupOnboardingAcknowledge, i18n.BackupOnboardingConfirm
	}
	if b.mode == restoreCloud || b.mode == restoreCloudBlocked {
		description = i18n.BackupCloudDescription
	}
	if b.restart {
		title = i18n.BackupRestart
		if b.restartFailed {
			title = i18n.BackupRestartFailedTitle
		}
	}
	b.sheet.layoutPanel(gtx, view, l.Text(title), func(gtx layout.Context, view ui.View) layout.Dimensions {
		if b.restartFailed {
			return view.Message(l.Text(i18n.BackupRestartFailed), view.Colors.ErrorInk)(gtx)
		}
		if pending {
			return view.Message(l.Text(i18n.BackupWorking), view.Colors.SecondaryInk)(gtx)
		}
		return view.List(&b.sheet.list).Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
			rows := []ui.ColumnChild{ui.Rigid(view.Message(l.Text(description), view.Colors.SecondaryInk))}
			if b.mode == restoreCloud || b.mode == restoreCloudBlocked {
				rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.BackupCloudPaused), view.Colors.SecondaryInk)))
			}
			if b.mode == restoreNormal || b.mode == restoreCloud {
				rows = append(rows, ui.Rigid(view.Body(ui.TextLabel, l.Text(i18n.BackupCurrent), view.Colors.Ink)),
					ui.Rigid(view.Message(fmt.Sprintf(l.Text(i18n.BackupHousehold), fallbackBackupValue(p.CurrentHousehold), fallbackBackupValue(p.CurrentCurrency)), view.Colors.SecondaryInk)),
					ui.Rigid(view.Message(fmt.Sprintf(l.Text(i18n.BackupCounts), p.CurrentAccounts, p.CurrentHoldings, p.CurrentActivities), view.Colors.SecondaryInk)))
			}
			rows = append(rows, ui.Rigid(view.Body(ui.TextLabel, l.Text(i18n.BackupCandidate), view.Colors.Ink)),
				ui.Rigid(view.Message(p.FileName, view.Colors.SecondaryInk)),
				ui.Rigid(view.Message(fmt.Sprintf(l.Text(i18n.BackupHousehold), fallbackBackupValue(p.BackupHousehold), fallbackBackupValue(p.BackupCurrency)), view.Colors.SecondaryInk)),
				ui.Rigid(view.Message(fmt.Sprintf(l.Text(i18n.BackupCounts), p.BackupAccounts, p.BackupHoldings, p.BackupActivities), view.Colors.SecondaryInk)))
			if b.mode == restoreNormal || b.mode == restoreOnboarding {
				rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.BackupClassesHelp), view.Colors.SecondaryInk)),
					ui.Rigid(view.Checkbox(&b.chrome, l.Text(i18n.BackupRestoreChrome))),
					ui.Rigid(view.Checkbox(&b.format, l.Text(i18n.BackupRestoreFormat))))
			}
			rows = append(rows, ui.Rigid(view.Checkbox(&b.acknowledged, l.Text(ack))),
				ui.Rigid(func(gtx layout.Context) layout.Dimensions {
					return b.confirmation.Layout(gtx, view, ui.FieldOptions{Label: i18n.BackupTypeConfirm})
				}))
			return (ui.Column{Gap: ui.Space12}).Layout(gtx, rows...)
		})
	}, func(gtx layout.Context) layout.Dimensions {
		if b.restartFailed {
			return view.PrimaryButton(&b.cancel, l.Text(i18n.StartupQuit))(gtx)
		}
		if pending {
			return layout.Dimensions{}
		}
		return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(8)}.Layout(gtx,
			layout.Rigid(view.Button(&b.cancel, l.Text(i18n.SettingsCancel))),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if !b.ready() {
					gtx = gtx.Disabled()
				}
				return view.ButtonOf(&b.confirm, ui.ButtonSpec{Variant: ui.ButtonDestructive, Title: l.Text(confirm), Fill: true})(gtx)
			}))
	}, !pending)
}
func fallbackBackupValue(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
