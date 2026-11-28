package desktop

import (
	"context"
	"errors"
	"fmt"
	"image"
	"strconv"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/accessibility"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui/lucide"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
)

type taskReviewIgnoreService interface {
	HistoryOrigin(context.Context) (*domain.HistoryOrigin, error)
	SetReviewSuppressionV2(context.Context, application.SetReviewSuppressionV2Input) (domain.ReviewSuppression, error)
}

type taskReviewIgnoreChoice uint8

const (
	taskReviewIgnoreSeven taskReviewIgnoreChoice = iota
	taskReviewIgnoreThirty
	taskReviewIgnoreDate
	taskReviewIgnoreAlways
)

const (
	taskReviewIgnorePermanentMode = "permanent"
	taskReviewIgnoreDateMode      = "until_date"
)

type taskReviewIgnoreState struct {
	menus      map[domain.InstrumentID]*ui.Select
	rowOrigin  image.Point
	rowWidth   int
	rowHeights []int
	draft      *taskReviewIgnoreDraft
	restore    domain.InstrumentID
	fallback   bool
	reposition bool
	notice     i18n.MessageID
	name       string
	retry      widget.Clickable
}

type taskReviewIgnoreDraft struct {
	id      domain.InstrumentID
	name    string
	choice  taskReviewIgnoreChoice
	modal   bool
	panel   analysisSheet
	dialog  ui.Confirmation
	overlay ui.Overlay
	date    ui.DatePicker
	save    widget.Clickable
	cancel  widget.Clickable

	location  <-chan historyResult[*time.Location]
	zone      *time.Location
	focusDate bool
	until     string
	issue     i18n.MessageID

	intent  *application.SetReviewSuppressionV2Input
	request <-chan historyResult[domain.ReviewSuppression]
}

func (p *tasksPage) reviewIgnoreOpen() bool {
	d := p.reviewIgnore.draft
	return p.tab == tasksInvestment && d != nil && d.modal
}

func (p *tasksPage) reviewIgnoreWriting() bool {
	return p.reviewIgnore.draft != nil && p.reviewIgnore.draft.request != nil
}

func (p *tasksPage) reviewIgnoreHeader(view ui.View, group domain.ReviewAlertGroup, title layout.Widget) layout.Widget {
	service, supported := p.checks.(taskReviewIgnoreService)
	_, idErr := domain.ParseInstrumentID(group.InstrumentID.String())
	return func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Flexed(1, title), layout.Rigid(taskReviewBadge(view, group.Status)),
		}
		if supported && idErr == nil {
			children = append(children,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					s, l := &p.reviewIgnore, view.Language
					if s.menus == nil {
						s.menus = make(map[domain.InstrumentID]*ui.Select)
					}
					menu := s.menus[group.InstrumentID]
					if menu == nil {
						menu = &ui.Select{}
						s.menus[group.InstrumentID] = menu
					}
					if s.restore == group.InstrumentID && gtx.Enabled() {
						gtx.Execute(key.FocusCmd{Tag: &menu.Trigger})
						s.restore = ""
					}
					labels := [...]string{
						fmt.Sprintf(l.Text(i18n.TasksReviewIgnoreDays), 7),
						fmt.Sprintf(l.Text(i18n.TasksReviewIgnoreDays), 30),
						l.Text(i18n.TasksReviewIgnoreUntil),
						l.Text(i18n.TasksReviewIgnorePermanent),
					}
					items := make([]ui.Choice, 0, len(labels))
					disabled := s.draft != nil || group.Status == taskReviewStatusIgnored ||
						p.request != nil || p.err != nil || p.reviewAck.intent != nil || p.reviewRefreshPending()
					for i, label := range labels {
						items = append(items, ui.Choice{ID: strconv.Itoa(i), Label: label, Disabled: disabled})
					}
					size, pad := gtx.Dp(ui.ControlCompact), gtx.Dp(ui.Space20)
					origin := s.rowOrigin.Add(image.Pt(s.rowWidth-pad-size, pad))
					bounds := image.Rectangle{Min: origin, Max: origin.Add(image.Pt(size, size))}
					label := fmt.Sprintf(l.Text(i18n.TasksReviewIgnoreMenu), group.DisplayName)
					menu.Menu(gtx, view, bounds, items, label, "", nil, nil, 208, func(id string) {
						index, err := strconv.Atoi(id)
						if err == nil && index >= 0 && index < len(labels) && !disabled {
							p.openReviewIgnore(service, group, taskReviewIgnoreChoice(index))
						}
					})
					view.Focus.Watch(gtx, &menu.Trigger)
					return view.ButtonOf(&menu.Trigger, ui.ButtonSpec{Variant: ui.ButtonGhost, Size: ui.ButtonCompact,
						Name: label, Icon: lucide.Ellipsis})(gtx)
				}))
		}
		return layout.Flex{Gap: gtx.Dp(ui.Space8)}.Layout(gtx, children...)
	}
}

func (p *tasksPage) openReviewIgnore(service taskReviewIgnoreService, group domain.ReviewAlertGroup, choice taskReviewIgnoreChoice) {
	d := &taskReviewIgnoreDraft{id: group.InstrumentID, name: group.DisplayName, choice: choice}
	p.reviewIgnore.draft, p.reviewIgnore.notice = d, i18n.NoMessage
	switch choice {
	case taskReviewIgnoreSeven, taskReviewIgnoreThirty:
		p.submitReviewIgnore(d)
	case taskReviewIgnoreDate:
		d.modal, d.panel = true, newAnalysisSheet()
		d.panel.modal, d.panel.width, d.focusDate = true, 450, true
		d.location = runHistoryRead(&p.workers, p.invalidate, func() (*time.Location, error) {
			origin, err := service.HistoryOrigin(p.ctx)
			if err != nil || origin == nil {
				return nil, err
			}
			return domain.LoadFinancialLocation(origin.Timezone)
		})
	case taskReviewIgnoreAlways:
		d.modal = true
		d.dialog.Open()
	}
	p.invalidate()
}

func (p *tasksPage) submitReviewIgnore(d *taskReviewIgnoreDraft) {
	if d.request != nil {
		return
	}
	if d.intent == nil {
		intent := application.SetReviewSuppressionV2Input{
			SuppressionID: string(domain.NewReviewSuppressionID()),
			MutationID:    domain.NewMutationID().String(),
			InstrumentID:  d.id.String(),
			Mode:          taskReviewIgnoreMode(d.choice),
		}
		switch d.choice {
		case taskReviewIgnoreSeven:
			intent.Days = 7
		case taskReviewIgnoreThirty:
			intent.Days = 30
		case taskReviewIgnoreDate:
			intent.UntilOn = d.until
		}
		d.intent = &intent
	}
	service := p.checks.(taskReviewIgnoreService)
	intent := *d.intent
	d.issue = i18n.NoMessage
	d.request = runHistoryRead(&p.workers, p.invalidate, func() (domain.ReviewSuppression, error) {
		return service.SetReviewSuppressionV2(p.ctx, intent)
	})
}

func taskReviewIgnoreMode(choice taskReviewIgnoreChoice) string {
	switch choice {
	case taskReviewIgnoreAlways:
		return taskReviewIgnorePermanentMode
	default:
		return taskReviewIgnoreDateMode
	}
}

func (p *tasksPage) pollReviewIgnore(gtx layout.Context, active bool) {
	s := &p.reviewIgnore
	d := s.draft
	if d == nil {
		return
	}
	select {
	case result := <-d.location:
		d.location, d.zone = nil, result.value
		if result.err != nil || d.zone == nil {
			d.issue = i18n.TasksReviewIgnoreTimezoneError
		}
	default:
	}
	select {
	case result := <-d.request:
		d.request = nil
		menu := s.menus[d.id]
		restore := d.modal || gtx.Focused(&s.retry) || menu != nil && (gtx.Focused(&menu.Trigger) || gtx.Focused(menu))
		var issue *domain.Error
		errors.As(result.err, &issue)
		switch {
		case result.err == nil && result.value.InstrumentID == d.id && result.value.RuleID == "" && result.value.Revision > 0:
			s.notice, s.name, s.draft = i18n.TasksReviewIgnoreSaved, d.name, nil
		case issue != nil && (issue.Code == domain.ErrConflict || issue.Code == domain.ErrNotFound):
			s.notice, s.draft = i18n.TasksReviewIgnoreChanged, nil
		case issue != nil && issue.Code == domain.ErrValidation:
			d.intent, d.issue = nil, i18n.TasksReviewIgnoreFailed
			if d.modal && d.choice == taskReviewIgnoreDate && issue.Field == "untilOn" {
				d.issue = i18n.TasksReviewIgnoreFutureDate
			}
			if !d.modal {
				s.notice, s.draft = d.issue, nil
			}
		default:
			d.issue = i18n.TasksReviewIgnoreUncertain
			if !d.modal {
				s.notice = d.issue
			}
		}
		if s.draft == nil || d.intent != nil {
			p.reviewAck.generation++
			p.resetReviewPage()
			p.invalidateTaskBadges()
			if p.reviewAck.onChange != nil {
				p.reviewAck.onChange()
			}
		}
		if s.draft == nil && restore && active && p.tab == tasksInvestment {
			s.restore, s.reposition = d.id, true
		}
		if active && p.tab == tasksInvestment {
			p.read()
			if sheet := p.reviewManagement.dialog; sheet != nil && sheet.mode == taskReviewIgnored && sheet.writing == nil {
				p.readReviewManagement()
			}
		}
	default:
	}
}

func (p *tasksPage) cancelReviewIgnore(gtx layout.Context, d *taskReviewIgnoreDraft) {
	s := &p.reviewIgnore
	if d.intent == nil {
		s.draft = nil
	} else {
		// Preserve the exact mutation after an uncertain response, even when
		// the user closes the dialog. The page's Retry verifies the same write.
		d.modal, s.notice = false, d.issue
	}
	s.restore = d.id
	gtx.Execute(op.InvalidateCmd{})
}

func (p *tasksPage) layoutReviewIgnoreNotice(gtx layout.Context, view ui.View) layout.Dimensions {
	s, l := &p.reviewIgnore, view.Language
	notice := l.Text(s.notice)
	ink := view.Colors.ErrorInk
	if s.notice == i18n.TasksReviewIgnoreSaved {
		notice, ink = fmt.Sprintf(notice, s.name), view.Colors.SecondaryInk
	}
	if d := s.draft; d != nil && !d.modal && d.request == nil && d.intent != nil {
		return (ui.Column{Gap: ui.Space4}).Layout(gtx,
			ui.Rigid(view.Message(notice, ink)),
			ui.Rigid(accountDetailButton(view, &s.retry, i18n.HistoryRetry, ui.ButtonOutline, func() {
				s.notice = i18n.NoMessage
				p.submitReviewIgnore(d)
			})))
	}
	return view.Message(notice, ink)(gtx)
}

func (p *tasksPage) layoutReviewIgnore(gtx layout.Context, view ui.View) {
	d, l := p.reviewIgnore.draft, view.Language
	busy := d.request != nil
	if d.choice == taskReviewIgnoreAlways {
		title := l.Text(i18n.TasksReviewIgnorePermanent)
		accessibility.Modal(gtx, &d.dialog, title, func(gtx layout.Context) layout.Dimensions {
			problem := ""
			if d.issue != i18n.NoMessage {
				problem = l.Text(d.issue)
			}
			d.dialog.Layout(gtx, view, ui.ConfirmationOptions{
				Title: title, Body: fmt.Sprintf(l.Text(i18n.TasksReviewIgnoreConfirm), d.name),
				Cancel: l.Text(i18n.InstitutionsCancel), Confirm: title, Problem: problem, Busy: busy,
			}, func() { p.cancelReviewIgnore(gtx, d) }, func() { p.submitReviewIgnore(d) })
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})
		return
	}
	view.Overlay = &d.overlay
	d.overlay.BeginFrame(gtx)
	if d.overlay.Trigger == nil && d.panel.dismissed(gtx, &d.date.Trigger, &d.save, &d.cancel) && !busy {
		p.cancelReviewIgnore(gtx, d)
		return
	}
	valid := false
	if d.zone != nil && d.until != "" {
		_, err := domain.ReviewSuppressionUntil(gtx.Now, d.zone.String(), 0, d.until)
		valid = err == nil
	}
	footer := func(gtx layout.Context) layout.Dimensions {
		if busy {
			gtx = gtx.Disabled()
		}
		if d.cancel.Clicked(gtx) {
			p.cancelReviewIgnore(gtx, d)
			return layout.Dimensions{}
		}
		label := i18n.TasksReviewIgnoreSave
		if d.intent != nil && !busy {
			label = i18n.HistoryRetry
		}
		if !busy && (valid || d.intent != nil) && d.save.Clicked(gtx) {
			p.submitReviewIgnore(d)
		}
		return accountDetailActions(view, []layout.Widget{
			view.Button(&d.cancel, l.Text(i18n.InstitutionsCancel)),
			func(gtx layout.Context) layout.Dimensions {
				if !valid && d.intent == nil {
					gtx = gtx.Disabled()
				}
				return view.PrimaryButton(&d.save, l.Text(label))(gtx)
			},
		})(gtx)
	}
	d.panel.layoutPanel(gtx, view, l.Text(i18n.TasksReviewIgnoreUntil), func(gtx layout.Context, body ui.View) layout.Dimensions {
		return d.layoutDate(gtx, body, busy)
	}, footer, !busy)
	d.overlay.Layout(gtx, view)
}

func (d *taskReviewIgnoreDraft) layoutDate(gtx layout.Context, view ui.View, busy bool) layout.Dimensions {
	l := view.Language
	if d.location != nil {
		return view.Message(l.Text(i18n.TasksChecksLoading), view.Colors.SecondaryInk)(gtx)
	}
	if d.zone == nil {
		return view.Message(l.Text(d.issue), view.Colors.ErrorInk)(gtx)
	}
	today := gtx.Now.In(d.zone).Format(time.DateOnly)
	day, _ := ui.ParseCivilDay(today)
	week := time.Monday
	if view.WeekStart == "sunday" {
		week = time.Sunday
	}
	options := ui.DateOptions{Today: today, Min: day.AddDate(0, 0, 1).Format(time.DateOnly),
		AllowFuture: true, WeekStart: week, Format: view.DateFormat}
	color, help := view.Colors.SecondaryInk, fmt.Sprintf(l.Text(i18n.TasksReviewIgnoreFutureDate), d.zone)
	if d.issue != i18n.NoMessage {
		color = view.Colors.ErrorInk
		if d.issue != i18n.TasksReviewIgnoreFutureDate {
			help = l.Text(d.issue)
		}
	}
	return (ui.Column{Gap: ui.Space8}).Layout(gtx,
		ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			if d.focusDate {
				gtx.Execute(key.FocusCmd{Tag: &d.date.Trigger})
				d.focusDate = false
			}
			d.date.Layout(gtx, view, ui.PickerField{Label: i18n.TasksReviewIgnoreResumeOn, Origin: view.Origin,
				Disabled: busy || d.intent != nil}, options, d.until, func(day string) {
				d.until, d.issue = day, i18n.NoMessage
			})
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(24+ui.ControlDefault))}
		}),
		ui.Rigid(view.Message(help, color)))
}

// Restore the actionable row if it survived the current filter. A successfully
// ignored row commonly disappears from the default view.
func (p *tasksPage) releaseReviewIgnoreFocus() {
	s := &p.reviewIgnore
	if !s.reposition {
		return
	}
	if p.review != nil {
		for _, item := range p.review.Items {
			if item.InstrumentID == s.restore {
				return
			}
		}
	}
	s.reposition, s.fallback, s.restore = false, true, ""
}

func (p *tasksPage) layoutReviewAlertRows(gtx layout.Context, view ui.View, origin image.Point) layout.Dimensions {
	rows := p.reviewRows(view)
	p.list.Position = restoredPosition(p.list.Position, len(rows))
	viewport := image.Rectangle{Min: origin, Max: origin.Add(gtx.Constraints.Max)}
	if view.Overlay != nil {
		view.Overlay.ScrollOutsidePanel(gtx, &p.list, viewport)
	}
	s := &p.reviewIgnore
	dims := pageListGapWithRowOrigins(gtx, view, &p.list, view.Language.Text(i18n.NavTasks), len(rows), ui.Space12,
		origin, &s.rowHeights, func(row image.Point, width, _ int) {
			s.rowOrigin, s.rowWidth = row.Add(image.Pt(0, p.list.Position.Offset)), width
		}, func(gtx layout.Context, i int) layout.Dimensions {
			return rows[i](gtx)
		})
	if view.Overlay != nil {
		view.Overlay.OffsetScrollAnchor(&p.list, viewport)
	}
	return dims
}
