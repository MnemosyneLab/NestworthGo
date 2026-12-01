package desktop

import (
	"context"
	"fmt"
	"image"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	infra "github.com/waltwang/nestworth-go/internal/infrastructure/continuousbackup"
	"github.com/waltwang/nestworth-go/internal/wailsapi/recovery"
)

const cloudCredentialActionWidth = 220

// Reuse the same continuous-backup adapter as Wails. Its manager owns
// credential validation, remote operations, retention and staging. Gio
// owns only drafts, redacted status, and explicit review interactions.
type cloudSettingsService interface {
	Status() (infra.View, error)
	Configure(context.Context, infra.Update) (infra.View, error)
	TestConnection(context.Context) error
	BackupNow(context.Context) error
	RecoveryPointPage(context.Context, string) (infra.RecoveryPointPage, error)
	InspectRestore(context.Context, infra.RecoveryPoint) (recovery.RestorePreviewDTO, error)
	RetentionStatus() (infra.RetentionStatus, error)
	ConfigureRetention(infra.RetentionUpdate) (infra.RetentionStatus, error)
	PreviewRetention(context.Context, int) (infra.RetentionPreview, error)
	ExecuteRetention(context.Context, infra.CleanupRequest) (infra.RetentionStatus, error)
	CancelCleanup()
}

type cloudStatus struct {
	view         infra.View
	retention    infra.RetentionStatus
	retentionErr error
}

type cloudAction uint8

const (
	cloudIdle cloudAction = iota
	cloudConfigure
	cloudTest
	cloudBackup
	cloudList
	cloudMore
	cloudInspect
	cloudRetentionConfigure
	cloudRetentionPreview
	cloudRetentionExecute
)

type cloudActionResult struct {
	view      infra.View
	page      infra.RecoveryPointPage
	preview   recovery.RestorePreviewDTO
	retention infra.RetentionStatus
	plan      infra.RetentionPreview
}

type settingsCloud struct {
	service     cloudSettingsService
	openRestore func(recovery.RestorePreviewDTO)

	current         *cloudStatus
	statusRead      <-chan historyResult[cloudStatus]
	nextRead        time.Time
	statusFailed    bool
	retentionFresh  bool
	action          cloudAction
	request         <-chan historyResult[cloudActionResult]
	problem, notice i18n.MessageID

	initialized                                                        bool
	enabled                                                            widget.Bool
	account, bucket, access, secret                                    ui.TextField
	revealAccess, revealSecret                                         bool
	showAccess, showSecret, save, discard, remove, test, backup, retry widget.Clickable

	points             []infra.RecoveryPoint
	pointButtons       []*widget.Clickable
	restoreFocus       *widget.Clickable
	returnRestoreFocus bool
	nextCursor         string
	listed             bool
	list, more         widget.Clickable

	days                                                                           int
	days30, days90, toggleRetention, applyRetention, previewRetention, clean, stop widget.Clickable
	plan                                                                           *infra.RetentionPreview
	review                                                                         cloudAction
	ack                                                                            widget.Bool
	cancelReview, confirmReview                                                    widget.Clickable
	returnFocus                                                                    *widget.Clickable
	retentionSheet                                                                 analysisSheet
	modalStop                                                                      widget.Clickable
}

// Long-running scheduled cleanup disables conflicting Data controls without
// preventing navigation; an interactive operation or review does block it.
func (c *settingsCloud) busy() bool {
	return c.action != cloudIdle || c.review != cloudIdle
}
func (c *settingsCloud) controlsBusy() bool {
	return c.busy() || (c.current != nil && c.current.retention.Running)
}
func (c *settingsCloud) resetForm() {
	if c.current == nil {
		return
	}
	c.enabled.Value = c.current.view.Enabled
	c.account.Editor.SetText(c.current.view.AccountID)
	c.bucket.Editor.SetText(c.current.view.Bucket)
	c.access.Editor.SetText("")
	c.secret.Editor.SetText("")
	c.revealAccess, c.revealSecret = false, false
	c.access.Editor.Mask, c.secret.Editor.Mask = '•', '•'
}
func (c *settingsCloud) leave() {
	c.resetForm()
	c.nextRead = time.Time{}
	c.plan = nil
	c.days = 0
}
func (c *settingsCloud) dirty() bool {
	if c.current == nil {
		return false
	}
	v := c.current.view
	return v.Enabled != c.enabled.Value || c.account.Text() != v.AccountID || c.bucket.Text() != v.Bucket ||
		c.access.Text() != "" || c.secret.Text() != ""
}
func (c *settingsCloud) partialPair() bool {
	return (strings.TrimSpace(c.access.Text()) == "") != (strings.TrimSpace(c.secret.Text()) == "")
}

func (c *settingsCloud) refresh(p *preferenceState) {
	if c.service == nil || c.statusRead != nil || c.action != cloudIdle || p.ctx.Err() != nil {
		return
	}
	c.statusRead = runHistoryRead(&p.workers, p.invalidate, func() (cloudStatus, error) {
		var result cloudStatus
		view, err := c.service.Status()
		if err == nil {
			result.view = view
			result.retention, result.retentionErr = c.service.RetentionStatus()
		}
		return result, err
	})
}

func (c *settingsCloud) update() {
	select {
	case result := <-c.statusRead:
		c.statusRead = nil
		c.statusFailed = result.err != nil
		if result.err == nil {
			wasDirty := c.dirty()
			old := c.current
			c.current = &result.value
			c.retentionFresh = true
			if !wasDirty && (old == nil || old.view.Enabled != result.value.view.Enabled || old.view.AccountID != result.value.view.AccountID || old.view.Bucket != result.value.view.Bucket) {
				c.resetForm()
			}
		}
	default:
	}
	select {
	case result := <-c.request:
		action := c.action
		c.request, c.action = nil, cloudIdle
		c.nextRead = time.Time{}
		c.review = cloudIdle
		c.ack.Value = false
		if result.err != nil {
			c.problem = i18n.CloudError
			if action >= cloudRetentionConfigure {
				c.problem = i18n.RetentionError
			}
			if action == cloudRetentionExecute {
				c.plan = nil
			}
			if action == cloudInspect {
				c.returnRestoreFocus = true
			}
			return
		}
		switch action {
		case cloudConfigure:
			c.current.view = result.value.view
			// Retention is scoped to the saved target. Never dispatch a new
			// target operation using the former target's retained status.
			c.retentionFresh = false
			c.resetForm()
			c.points, c.pointButtons, c.nextCursor, c.listed = nil, nil, "", false
			c.plan, c.days = nil, 0
			c.notice = i18n.CloudSaved
		case cloudTest:
			c.notice = i18n.CloudConnectionPassed
		case cloudList, cloudMore:
			if action == cloudList {
				c.points, c.pointButtons = nil, nil
			}
			c.listed = true
			c.points = append(c.points, result.value.page.Points...)
			for range result.value.page.Points {
				c.pointButtons = append(c.pointButtons, new(widget.Clickable))
			}
			c.nextCursor = result.value.page.NextCursor
		case cloudInspect:
			if c.openRestore != nil {
				c.openRestore(result.value.preview)
			}
		case cloudRetentionConfigure:
			c.current.retention = result.value.retention
			c.plan, c.days = nil, 0
		case cloudRetentionPreview:
			c.plan = &result.value.plan
		case cloudRetentionExecute:
			c.current.retention = result.value.retention
			c.plan = nil
		}
	default:
	}
}

func (c *settingsCloud) start(p *preferenceState, action cloudAction, work func(context.Context) (cloudActionResult, error)) {
	if c.service == nil || c.action != cloudIdle || p.ctx.Err() != nil {
		return
	}
	// Retire a status read that predates the operation. Its buffered result is
	// safe to abandon and cannot overwrite a newer configuration response.
	c.statusRead = nil
	c.action, c.problem, c.notice = action, i18n.NoMessage, i18n.NoMessage
	// Once a mutation/remote request has been submitted, own its result even
	// if the window is dismissing. The preference worker group is joined by
	// the desktop before dependent service handles close.
	c.request = runHistoryRead(&p.workers, p.invalidate, func() (cloudActionResult, error) {
		return work(p.ctx)
	})
}

func (c *settingsCloud) configure(p *preferenceState, remove bool) {
	if c.current == nil || c.controlsBusy() || (!remove && (!c.dirty() || c.partialPair())) {
		return
	}
	u := infra.Update{Enabled: c.enabled.Value, AccountID: c.account.Text(), Bucket: c.bucket.Text(), AccessKeyID: c.access.Text(), SecretAccessKey: c.secret.Text()}
	if remove {
		// Removing stored credentials is explicit, disables backup, and does
		// not apply any unrelated unsaved target or new secret draft.
		u = infra.Update{AccountID: c.current.view.AccountID, Bucket: c.current.view.Bucket, RemoveCredentials: true}
	}
	c.start(p, cloudConfigure, func(ctx context.Context) (cloudActionResult, error) {
		v, err := c.service.Configure(ctx, u)
		return cloudActionResult{view: v}, err
	})
}
func (c *settingsCloud) recoveryPage(p *preferenceState, more bool) {
	action, cursor := cloudList, ""
	if more {
		action, cursor = cloudMore, c.nextCursor
	}
	c.start(p, action, func(ctx context.Context) (cloudActionResult, error) {
		page, err := c.service.RecoveryPointPage(ctx, cursor)
		return cloudActionResult{page: page}, err
	})
}
func (c *settingsCloud) inspect(p *preferenceState, point infra.RecoveryPoint) {
	c.start(p, cloudInspect, func(ctx context.Context) (cloudActionResult, error) {
		v, err := c.service.InspectRestore(ctx, point)
		return cloudActionResult{preview: v}, err
	})
}
func (c *settingsCloud) retentionDays() int {
	if c.days == 30 || c.days == 90 {
		return c.days
	}
	if c.current != nil && c.current.retention.Days == 90 {
		return 90
	}
	return 30
}
func (c *settingsCloud) retentionReady() bool {
	if !c.retentionFresh || c.plan == nil || c.plan.Token == "" || !c.plan.Ready || c.current == nil || !c.current.retention.Enabled || c.retentionDays() != c.current.retention.Days {
		return false
	}
	for _, item := range c.plan.Items {
		if item.Eligible {
			return true
		}
	}
	return false
}
func (c *settingsCloud) configureRetention(p *preferenceState, enabled, acknowledged bool) {
	u := infra.RetentionUpdate{Enabled: enabled, Days: c.retentionDays(), Acknowledged: acknowledged}
	c.start(p, cloudRetentionConfigure, func(context.Context) (cloudActionResult, error) {
		v, err := c.service.ConfigureRetention(u)
		return cloudActionResult{retention: v}, err
	})
}
func (c *settingsCloud) previewCleanup(p *preferenceState) {
	c.plan = nil
	days := c.retentionDays()
	c.start(p, cloudRetentionPreview, func(ctx context.Context) (cloudActionResult, error) {
		v, err := c.service.PreviewRetention(ctx, days)
		return cloudActionResult{plan: v}, err
	})
}
func (c *settingsCloud) openRetentionReview(action cloudAction, trigger *widget.Clickable) {
	c.review, c.returnFocus = action, trigger
	c.retentionSheet = newAnalysisSheet()
	c.retentionSheet.width, c.retentionSheet.modal = 540, true
	c.ack.Value = false
}
func (c *settingsCloud) cancelRetentionReview() {
	c.review = cloudIdle
	c.ack.Value = false
}
func (c *settingsCloud) confirmRetentionReview(p *preferenceState) {
	if !c.ack.Value || c.action != cloudIdle || c.review == cloudIdle {
		return
	}
	switch c.review {
	case cloudRetentionConfigure:
		c.configureRetention(p, true, true)
	case cloudRetentionExecute:
		if !c.retentionReady() {
			return
		}
		u := infra.CleanupRequest{Token: c.plan.Token, Acknowledged: true}
		c.start(p, cloudRetentionExecute, func(ctx context.Context) (cloudActionResult, error) {
			v, err := c.service.ExecuteRetention(ctx, u)
			return cloudActionResult{retention: v}, err
		})
	}
}
func cloudStamp(view ui.View, value string) string {
	if value == "" {
		return view.Language.Text(i18n.CloudNever)
	}
	if t, err := time.Parse(time.RFC3339Nano, value); err == nil {
		zone := view.TimeLocation
		if zone == nil {
			zone = time.Local
		}
		return tradeTimestamp(view, t, zone)
	}
	return view.Language.Text(i18n.CloudNever)
}
func cloudStateID(state string) i18n.MessageID {
	switch state {
	case "disabled":
		return i18n.CloudStatesDisabled
	case "preparing":
		return i18n.CloudStatesPreparing
	case "backing-up":
		return i18n.CloudStatesBackingUp
	case "recent-backup-confirmed":
		return i18n.CloudStatesRecentBackupConfirmed
	case "retrying":
		return i18n.CloudStatesRetrying
	case "error":
		return i18n.CloudStatesError
	}
	return i18n.CloudUnavailable
}
func retentionResultID(result string) i18n.MessageID {
	switch result {
	case "", "none":
		return i18n.RetentionResultsNone
	case "running":
		return i18n.RetentionResultsRunning
	case "completed":
		return i18n.RetentionResultsCompleted
	case "skipped":
		return i18n.RetentionResultsSkipped
	}
	return i18n.RetentionResultsStopped
}
func retentionReasonID(reason string) i18n.MessageID {
	switch reason {
	case "current":
		return i18n.RetentionReasonsCurrent
	case "restore-preview":
		return i18n.RetentionReasonsRestorePreview
	case "unknown-owner":
		return i18n.RetentionReasonsUnknownOwner
	case "deleted":
		return i18n.RetentionReasonsDeleted
	case "verified-survivor":
		return i18n.RetentionReasonsVerifiedSurvivor
	case "unreliable-seal":
		return i18n.RetentionReasonsUnreliableSeal
	case "missing-data":
		return i18n.RetentionReasonsMissingData
	case "insufficient-survivors":
		return i18n.RetentionReasonsInsufficientSurvivors
	case "within-retention":
		return i18n.RetentionReasonsWithinRetention
	case "expired-sealed":
		return i18n.RetentionReasonsExpiredSealed
	case "resume-deletion":
		return i18n.RetentionReasonsResumeDeletion
	}
	return i18n.RetentionReasonsUnsealed
}

func cloudButton(view ui.View, button *widget.Clickable, label i18n.MessageID, disabled bool) ui.ColumnChild {
	return ui.Rigid(func(gtx layout.Context) layout.Dimensions {
		if disabled {
			gtx = gtx.Disabled()
		}
		return layout.W.Layout(gtx, view.Button(button, view.Language.Text(label)))
	})
}

func (c *settingsCloud) card(gtx layout.Context, view ui.View, prefs *preferenceState) layout.Dimensions {
	c.update()
	if !c.initialized {
		c.account, c.bucket, c.access, c.secret = ui.NewTextField(true), ui.NewTextField(true), ui.NewTextField(true), ui.NewTextField(true)
		c.access.Editor.Mask, c.secret.Editor.Mask = '•', '•'
		c.initialized = true
	}
	if c.service != nil && (c.nextRead.IsZero() || !gtx.Now.Before(c.nextRead)) {
		c.refresh(prefs)
		c.nextRead = gtx.Now.Add(2 * time.Second)
	}
	if c.service != nil {
		gtx.Execute(op.InvalidateCmd{At: c.nextRead})
	}
	return settingsParityCard(gtx, view, view.Language.Text(i18n.CloudTitle), func(gtx layout.Context, view ui.View) layout.Dimensions {
		l := view.Language
		rows := []ui.ColumnChild{ui.Rigid(view.Message(l.Text(i18n.CloudDescription), view.Colors.SecondaryInk)), ui.Rigid(view.Message(l.Text(i18n.CloudSensitive), view.Colors.SecondaryInk))}
		if c.current == nil {
			if c.service == nil || c.statusFailed {
				rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.CloudUnavailable), view.Colors.ErrorInk)))
				if c.service != nil {
					if c.retry.Clicked(gtx) {
						c.refresh(prefs)
					}
					rows = append(rows, cloudButton(view, &c.retry, i18n.CloudRetry, c.statusRead != nil))
				}
			} else {
				rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.SettingsLoading), view.Colors.SecondaryInk)))
			}
			return (ui.Column{Gap: ui.Space8}).Layout(gtx, rows...)
		}
		rows = append(rows, ui.Rigid(func(gtx layout.Context) layout.Dimensions { return c.form(gtx, view, prefs) }))
		if c.action != cloudIdle {
			rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.SettingsPending), view.Colors.SecondaryInk)))
		}
		status := c.current.view
		rows = append(rows,
			ui.Rigid(view.Message(l.Text(i18n.CloudStatus)+": "+l.Text(cloudStateID(status.State)), view.Colors.Ink)),
			ui.Rigid(view.Message(l.Text(i18n.CloudLastSuccess)+": "+cloudStamp(view, status.LastSuccessfulBackup), view.Colors.Ink)),
			ui.Rigid(view.Message(l.Text(i18n.CloudLastAttempt)+": "+cloudStamp(view, status.LastAttempt), view.Colors.Ink)),
			ui.Rigid(view.Message(l.Text(i18n.CloudSuccessHelp), view.Colors.SecondaryInk)))
		if c.notice != i18n.NoMessage {
			rows = append(rows, ui.Rigid(view.Message(l.Text(c.notice), view.Colors.Success)))
		}
		if c.problem != i18n.NoMessage || c.statusFailed || status.ErrorSummary != "" {
			problem := c.problem
			if problem == i18n.NoMessage {
				problem = i18n.CloudError
			}
			rows = append(rows, ui.Rigid(view.Message(l.Text(problem), view.Colors.ErrorInk)))
		}
		rows = append(rows, ui.Rigid(func(gtx layout.Context) layout.Dimensions { return c.retentionCard(gtx, view, prefs) }),
			ui.Rigid(func(gtx layout.Context) layout.Dimensions { return c.recoveryCard(gtx, view, prefs) }))
		return (ui.Column{Gap: ui.Space12}).Layout(gtx, rows...)
	})
}

func (c *settingsCloud) form(gtx layout.Context, view ui.View, prefs *preferenceState) layout.Dimensions {
	l := view.Language
	disabled := c.controlsBusy() || prefs.busy || !gtx.Enabled()
	if disabled {
		gtx = gtx.Disabled()
	}
	current := c.current.view
	if !disabled {
		if c.showAccess.Clicked(gtx) {
			c.revealAccess = !c.revealAccess
		}
		if c.showSecret.Clicked(gtx) {
			c.revealSecret = !c.revealSecret
		}

	}
	if c.controlsBusy() {
		gtx = gtx.Disabled()
		disabled = true
	}
	secretField := func(field *ui.TextField, show *widget.Clickable, revealed bool, label i18n.MessageID) layout.Widget {
		return func(g layout.Context) layout.Dimensions {
			field.Editor.Mask = '•'
			title := i18n.SettingsSecretShow
			if revealed {
				field.Editor.Mask = 0
				title = i18n.SettingsSecretHide
			}
			children := []layout.FlexChild{
				layout.Rigid(view.Body(ui.TextLabel, l.Text(label), view.Colors.Ink)),
				layout.Rigid(func(g layout.Context) layout.Dimensions {
					if g.Constraints.Max.X < g.Dp(cloudCredentialActionWidth) {
						return layout.Flex{Axis: layout.Vertical, Gap: g.Dp(4)}.Layout(g, layout.Rigid(func(g layout.Context) layout.Dimensions {
							return field.Layout(g, view, ui.FieldOptions{AccessibleName: l.Text(label), Disabled: disabled})
						}), layout.Rigid(view.Button(show, l.Text(title))))
					}
					return layout.Flex{Alignment: layout.Middle, Gap: g.Dp(6)}.Layout(g,
						layout.Flexed(1, func(g layout.Context) layout.Dimensions {
							return field.Layout(g, view, ui.FieldOptions{AccessibleName: l.Text(label), Disabled: disabled})
						}),
						layout.Rigid(view.ButtonOf(show, ui.ButtonSpec{Title: l.Text(title), Variant: ui.ButtonOutline, Toggle: true, Selected: revealed})))
				})}
			if current.CredentialsConfigured {
				children = append(children, layout.Rigid(view.Message(l.Text(i18n.CloudCredentialConfigured), view.Colors.Success)))
			}
			return layout.Flex{Axis: layout.Vertical, Gap: g.Dp(6)}.Layout(g, children...)
		}
	}

	// Evaluate submit after the fields have consumed this frame's edit events.
	// This makes an edit and click in one frame act on the visible draft.
	action := func(button *widget.Clickable, label i18n.MessageID, allowed func() bool, apply func()) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			if disabled || c.controlsBusy() || !allowed() {
				gtx = gtx.Disabled()
			}
			if gtx.Enabled() && button.Clicked(gtx) {
				apply()
				gtx.Execute(op.InvalidateCmd{})
				if c.controlsBusy() {
					gtx = gtx.Disabled()
				}
			}
			variant := ui.ButtonOutline
			if button == &c.save {
				variant = ui.ButtonPrimary
			}
			return view.ButtonOf(button, ui.ButtonSpec{Title: l.Text(label), Variant: variant})(gtx)
		}
	}
	rows := []ui.ColumnChild{
		ui.Rigid(view.Checkbox(&c.enabled, l.Text(i18n.CloudEnable))),
		ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			return (ui.Grid{MinColumn: settingsMinColumn, Gap: settingsGap, MaxColumns: 2}).Layout(gtx, view, 2, func(gtx layout.Context, view ui.View, i int) layout.Dimensions {
				field, id := &c.account, i18n.CloudAccount
				if i == 1 {
					field, id = &c.bucket, i18n.CloudBucket
				}
				return field.Layout(gtx, view, ui.FieldOptions{Label: id, Disabled: disabled})
			})
		}),
		ui.Rigid(func(g layout.Context) layout.Dimensions {
			return (ui.Grid{MinColumn: settingsMinColumn, Gap: settingsGap, MaxColumns: 2}).Layout(g, view, 2, func(g layout.Context, v ui.View, i int) layout.Dimensions {
				if i == 0 {
					return secretField(&c.access, &c.showAccess, c.revealAccess, i18n.CloudAccess)(g)
				}
				return secretField(&c.secret, &c.showSecret, c.revealSecret, i18n.CloudSecret)(g)
			})
		}),
		ui.Rigid(view.Message(l.Text(i18n.CloudPairHelp), view.Colors.SecondaryInk)),
	}
	actions := []layout.Widget{
		action(&c.save, i18n.CloudSave, func() bool { return c.dirty() && !c.partialPair() }, func() { c.configure(prefs, false) }),
		action(&c.discard, i18n.SettingsCancel, c.dirty, func() { c.resetForm(); c.problem, c.notice = i18n.NoMessage, i18n.NoMessage }),
	}
	if current.CredentialsConfigured {
		actions = append(actions, action(&c.remove, i18n.CloudRemovePair, func() bool { return true }, func() { c.configure(prefs, true) }),
			action(&c.test, i18n.CloudTest, func() bool { return !c.dirty() }, func() {
				c.start(prefs, cloudTest, func(ctx context.Context) (cloudActionResult, error) {
					return cloudActionResult{}, c.service.TestConnection(ctx)
				})
			}))
	}
	actions = append(actions, action(&c.backup, i18n.CloudNow, func() bool { return current.Enabled && !c.dirty() }, func() {
		c.start(prefs, cloudBackup, func(ctx context.Context) (cloudActionResult, error) {
			return cloudActionResult{}, c.service.BackupNow(ctx)
		})
	}))

	rows = append(rows, ui.Rigid(func(g layout.Context) layout.Dimensions {
		return ui.Wrap{Gap: ui.Space8}.Layout(g, len(actions), func(g layout.Context, i int) layout.Dimensions { return actions[i](g) })
	}))

	return (ui.Column{Gap: ui.Space8}).Layout(gtx, rows...)
}

func (c *settingsCloud) retentionCard(gtx layout.Context, view ui.View, prefs *preferenceState) layout.Dimensions {
	l := view.Language
	r := c.current.retention
	rows := []ui.ColumnChild{ui.Rigid(view.Body(ui.TextHeading, l.Text(i18n.RetentionTitle), view.Colors.Ink)), ui.Rigid(view.Message(l.Text(i18n.RetentionDescription), view.Colors.SecondaryInk))}
	if !c.retentionFresh {
		label := i18n.SettingsLoading
		if c.statusFailed {
			label = i18n.RetentionError
		}
		rows = append(rows, ui.Rigid(view.Message(l.Text(label), view.Colors.SecondaryInk)))
		return (ui.Column{Gap: ui.Space8}).Layout(gtx, rows...)
	}
	if c.current.retentionErr != nil {
		rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.RetentionError), view.Colors.ErrorInk)))
		return (ui.Column{Gap: ui.Space8}).Layout(gtx, rows...)
	}
	disabled := c.controlsBusy() || c.dirty() || !c.current.view.CredentialsConfigured || prefs.busy || !gtx.Enabled()
	if !disabled {
		if c.days30.Clicked(gtx) {
			c.days = 30
			c.plan = nil
		}
		if c.days90.Clicked(gtx) {
			c.days = 90
			c.plan = nil
		}
		if c.toggleRetention.Clicked(gtx) {
			if r.Enabled {
				c.configureRetention(prefs, false, false)
			} else {
				c.openRetentionReview(cloudRetentionConfigure, &c.toggleRetention)
			}
		}
		if c.retentionDays() != r.Days && c.applyRetention.Clicked(gtx) {
			if r.Enabled {
				c.openRetentionReview(cloudRetentionConfigure, &c.applyRetention)
			} else {
				c.configureRetention(prefs, false, false)
			}
		}
		if c.previewRetention.Clicked(gtx) {
			c.previewCleanup(prefs)
		}
		if c.retentionReady() && c.clean.Clicked(gtx) {
			c.openRetentionReview(cloudRetentionExecute, &c.clean)
		}
	}
	disabled = disabled || c.controlsBusy()
	if c.returnFocus != nil && c.review == cloudIdle {
		gtx.Execute(key.FocusCmd{Tag: c.returnFocus})
		c.returnFocus = nil
	}
	rows = append(rows,
		ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			if disabled {
				gtx = gtx.Disabled()
			}
			return view.TabButton(&c.toggleRetention, l.Text(i18n.RetentionEnable), r.Enabled)(gtx)
		}),
		ui.Rigid(view.Message(l.Text(i18n.RetentionPeriod), view.Colors.Ink)),
		ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			if disabled {
				gtx = gtx.Disabled()
			}
			return layout.Flex{Gap: gtx.Dp(ui.Space8)}.Layout(gtx,
				layout.Rigid(view.TabButton(&c.days30, fmt.Sprintf(l.Text(i18n.RetentionDays), 30), c.retentionDays() == 30)),
				layout.Rigid(view.TabButton(&c.days90, fmt.Sprintf(l.Text(i18n.RetentionDays), 90), c.retentionDays() == 90)))
		}))
	if c.retentionDays() != r.Days {
		rows = append(rows, cloudButton(view, &c.applyRetention, i18n.RetentionApply, disabled))
	}
	rows = append(rows, cloudButton(view, &c.previewRetention, i18n.RetentionPreview, disabled), cloudButton(view, &c.clean, i18n.RetentionClean, disabled || !c.retentionReady()))
	if r.Running || c.action == cloudRetentionExecute || c.action == cloudRetentionPreview {
		if c.stop.Clicked(gtx) && gtx.Enabled() {
			// CancelCleanup is a bounded local cancellation signal, not I/O.
			c.service.CancelCleanup()
		}
		rows = append(rows, cloudButton(view, &c.stop, i18n.RetentionStop, false))
	}
	scanned, eligible, stamp := r.ScannedBytes, r.EligibleBytes, r.ScannedAt
	if c.plan != nil {
		scanned, eligible, stamp = c.plan.ScannedBytes, c.plan.EligibleBytes, c.plan.ScannedAt
	}
	rows = append(rows, ui.Rigid(view.Message(fmt.Sprintf(l.Text(i18n.RetentionScan), strconv.FormatInt(scanned, 10), strconv.FormatInt(eligible, 10), cloudStamp(view, stamp)), view.Colors.SecondaryInk)),
		ui.Rigid(view.Message(fmt.Sprintf(l.Text(i18n.RetentionLast), cloudStamp(view, r.LastCleanup), l.Text(retentionResultID(r.Result))), view.Colors.SecondaryInk)))
	if r.ErrorSummary != "" {
		rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.RetentionError), view.Colors.ErrorInk)))
	}
	if c.plan != nil {
		if !c.plan.Ready {
			rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.RetentionInsufficient), view.Colors.SecondaryInk)))
		}
		if len(c.plan.Items) == 0 {
			rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.RetentionEmpty), view.Colors.SecondaryInk)))
		} else {
			rows = append(rows, ui.Rigid(view.Body(ui.TextLabel, l.Text(i18n.RetentionCandidates), view.Colors.Ink)))
			for _, item := range c.plan.Items {
				rows = append(rows, ui.Rigid(view.Message(item.StreamID+" · "+strconv.FormatInt(item.Bytes, 10)+" "+l.Text(i18n.RetentionBytes)+" · "+l.Text(retentionReasonID(item.Reason)), view.Colors.SecondaryInk)))
			}
		}
	}
	return (ui.Column{Gap: ui.Space8}).Layout(gtx, rows...)
}

// Use the same bounded, scrolling review panel as local recovery. The
// background page remains disabled and the original action regains focus.
func (c *settingsCloud) reviewOpen() bool { return c.review != cloudIdle }
func (c *settingsCloud) layoutReview(gtx layout.Context, view ui.View, prefs *preferenceState) {
	l := view.Language
	if !c.reviewOpen() {
		return
	}
	pending := c.action != cloudIdle
	if c.retentionSheet.dismissed(gtx, &c.cancelReview, &c.confirmReview, &c.ack, &c.modalStop) && !pending {
		c.cancelRetentionReview()
		gtx.Execute(op.InvalidateCmd{})
		return
	}
	if !pending && c.cancelReview.Clicked(gtx) {
		c.cancelRetentionReview()
		gtx.Execute(op.InvalidateCmd{})
		return
	}
	actionTitle, confirmTitle := i18n.RetentionEnable, i18n.RetentionConfirmEnable
	if c.review == cloudRetentionExecute {
		actionTitle, confirmTitle = i18n.RetentionClean, i18n.RetentionConfirmDelete
	}
	c.retentionSheet.layoutPanel(gtx, view, l.Text(actionTitle), func(gtx layout.Context, view ui.View) layout.Dimensions {
		return view.List(&c.retentionSheet.list).Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
			rows := []ui.ColumnChild{ui.Rigid(view.Message(l.Text(i18n.RetentionWarning), view.Colors.Ink))}
			if pending {
				rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.SettingsPending), view.Colors.SecondaryInk)))
			} else {
				rows = append(rows, ui.Rigid(view.Checkbox(&c.ack, l.Text(i18n.RetentionAcknowledge))))
			}
			return (ui.Column{Gap: ui.Space12}).Layout(gtx, rows...)
		})
	}, func(gtx layout.Context) layout.Dimensions {
		if pending {
			if c.action == cloudRetentionExecute {
				if c.modalStop.Clicked(gtx) {
					c.service.CancelCleanup()
				}
				return view.Button(&c.modalStop, l.Text(i18n.RetentionStop))(gtx)
			}
			return layout.Dimensions{}
		}
		return (ui.Column{Gap: ui.Space8}).Layout(gtx,
			cloudButton(view, &c.cancelReview, i18n.SettingsCancel, false),
			ui.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !c.ack.Value {
					gtx = gtx.Disabled()
				}
				if gtx.Enabled() && c.confirmReview.Clicked(gtx) {
					c.confirmRetentionReview(prefs)
					gtx.Execute(op.InvalidateCmd{})
				}
				return layout.W.Layout(gtx, view.ButtonOf(&c.confirmReview, ui.ButtonSpec{Title: l.Text(confirmTitle), Variant: ui.ButtonDestructive}))
			}))
	}, !pending)
}

func (c *settingsCloud) recoveryCard(gtx layout.Context, view ui.View, prefs *preferenceState) layout.Dimensions {
	l := view.Language
	disabled := c.controlsBusy() || c.dirty() || !c.current.view.CredentialsConfigured || prefs.busy || !gtx.Enabled()
	if !disabled {
		if c.returnRestoreFocus && c.restoreFocus != nil {
			gtx.Execute(key.FocusCmd{Tag: c.restoreFocus})
			c.returnRestoreFocus = false
		}
		if c.list.Clicked(gtx) {
			c.recoveryPage(prefs, false)
		}
		if c.nextCursor != "" && c.more.Clicked(gtx) {
			c.recoveryPage(prefs, true)
		}
		for i, point := range c.points {
			if c.pointButtons[i].Clicked(gtx) {
				c.restoreFocus = c.pointButtons[i]
				c.inspect(prefs, point)
				break
			}
		}
	}
	disabled = disabled || c.controlsBusy()
	rows := []ui.ColumnChild{ui.Rigid(view.Body(ui.TextHeading, l.Text(i18n.CloudRecovery), view.Colors.Ink)), ui.Rigid(view.Message(l.Text(i18n.CloudRecoveryHelp), view.Colors.SecondaryInk)), cloudButton(view, &c.list, i18n.CloudList, disabled)}
	if c.listed && len(c.points) == 0 && c.nextCursor == "" {
		rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.CloudEmpty), view.Colors.SecondaryInk)))
	}
	if len(c.points) > 0 {
		rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.CloudLoadedOnly), view.Colors.SecondaryInk)))
		for i, point := range c.points {
			rows = append(rows, ui.Rigid(func(gtx layout.Context) layout.Dimensions {
				if disabled {
					gtx = gtx.Disabled()
				}
				return (ui.Column{Gap: ui.Space4}).Layout(gtx,
					ui.Rigid(view.Message(cloudStamp(view, point.CapturedAt)+" · "+point.StreamID+" · "+point.TXID, view.Colors.SecondaryInk)),
					ui.Rigid(func(gtx layout.Context) layout.Dimensions {
						// Separate labeled action for each exact point; no unreviewed install.
						gtx.Constraints.Min = image.Point{}
						return view.ButtonOf(c.pointButtons[i], ui.ButtonSpec{Title: l.Text(i18n.CloudPreview), Description: cloudStamp(view, point.CapturedAt), Variant: ui.ButtonOutline})(gtx)
					}))
			}))
		}
	}
	if c.nextCursor != "" {
		rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.CloudMoreHelp), view.Colors.SecondaryInk)), cloudButton(view, &c.more, i18n.CloudLoadMore, disabled))
	}
	return (ui.Column{Gap: ui.Space8}).Layout(gtx, rows...)
}
