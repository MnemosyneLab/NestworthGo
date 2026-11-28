package desktop

import (
	"fmt"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/domain"
)

const taskUpcomingPageSize = 50

type taskUpcomingFilter int

const (
	taskUpcomingAll taskUpcomingFilter = iota
	taskUpcomingDue
	taskUpcomingReservations
	taskUpcomingScheduled
)

var taskUpcomingFilters = [...]i18n.MessageID{
	i18n.TasksUpcomingAll, i18n.TasksUpcomingReceiptFilter, i18n.TasksUpcomingReserveFilter, i18n.TasksUpcomingScheduleFilter,
}

func (f taskUpcomingFilter) matches(row domain.UpcomingAction) bool {
	if row.Group != "attention" && row.Group != "scheduled" {
		return false
	}
	switch f {
	case taskUpcomingDue:
		return row.Phase == "receipt_due"
	case taskUpcomingReservations:
		return row.Kind == "reservation_shortfall" || row.Kind == "reservation_unresolved"
	case taskUpcomingScheduled:
		return row.Group == "scheduled"
	default:
		return true
	}
}

func (p *tasksPage) upcomingFilterTabs(view ui.View) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return view.TabTrack(gtx, len(taskUpcomingFilters), func(gtx layout.Context, i int) layout.Dimensions {
			filter, button := taskUpcomingFilter(i), &p.upcomingTabs[i]
			if button.Clicked(gtx) && filter != p.upcomingFilter {
				p.upcomingFilter, p.upcomingLimit = filter, taskUpcomingPageSize
				gtx.Execute(op.InvalidateCmd{})
			}
			view.Focus.Watch(gtx, button)
			return view.TabSegment(button, view.Language.Text(taskUpcomingFilters[i]), filter == p.upcomingFilter)(gtx)
		})
	}
}

func (p *tasksPage) upcomingRows(view ui.View, rows []layout.Widget, items []domain.UpcomingAction) []layout.Widget {
	var attention, scheduled, filtered []domain.UpcomingAction
	for _, row := range items {
		if !p.upcomingFilter.matches(row) {
			continue
		}
		switch {
		case p.upcomingFilter != taskUpcomingAll:
			filtered = append(filtered, row)
		case row.Group == "attention":
			attention = append(attention, row)
		default:
			scheduled = append(scheduled, row)
		}
	}
	if len(attention)+len(scheduled)+len(filtered) == 0 {
		return append(rows, upcomingSection(upcomingEmpty(view)))
	}

	limit := max(p.upcomingLimit, taskUpcomingPageSize)
	counts, l := p.current.Counts, view.Language
	for _, section := range []struct {
		items []domain.UpcomingAction
		title i18n.MessageID
		count int
	}{{attention, i18n.TasksAttention, counts.Attention}, {scheduled, i18n.TasksScheduled, counts.Scheduled}, {filtered, i18n.NoMessage, 0}} {
		if len(section.items) == 0 {
			continue
		}
		if section.title != i18n.NoMessage {
			title := fmt.Sprintf("%s · %d", l.Text(section.title), section.count)
			rows = append(rows, upcomingSectionHeading(view, title))
		}
		shown := section.items[:min(len(section.items), limit)]
		for i, row := range shown {
			rows = append(rows, p.card(view, row, i == 0 && section.title == i18n.NoMessage, i == len(shown)-1))
		}
	}
	if len(attention) > limit || len(scheduled) > limit || len(filtered) > limit {
		rows = append(rows, upcomingSection(func(gtx layout.Context) layout.Dimensions {
			if p.upcomingMore.Clicked(gtx) {
				p.upcomingLimit = limit + taskUpcomingPageSize
				gtx.Execute(op.InvalidateCmd{})
			}
			return layout.Center.Layout(gtx, view.ButtonOf(&p.upcomingMore, ui.ButtonSpec{
				Variant: ui.ButtonOutline, Title: l.Text(i18n.TasksShowMoreActions),
			}))
		}))
	}
	return rows
}
