package desktop

import (
	"gioui.org/layout"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui/lucide"
)

const tasksIntroWide = 780

func (p *tasksPage) taskCategoryCount(tab tasksTab) int {
	switch {
	case p.tab == tasksUpcoming && tab == tasksUpcoming && p.current != nil:
		return p.current.Counts.Attention
	case p.tab == tasksInvestment && tab == tasksInvestment && p.review != nil:
		return p.review.Summary.ActionableRules
	default:
		return p.taskBadges.values[tab]
	}
}

func (p *tasksPage) tasksAllClear() bool {
	return p.taskBadges.complete && p.err == nil &&
		p.taskCategoryCount(tasksUpcoming) == 0 && p.taskCategoryCount(tasksInvestment) == 0 &&
		p.taskCategoryCount(tasksReconciliation) == 0
}

func (p *tasksPage) layoutTasksIntro(view ui.View) layout.Widget {
	l := view.Language
	description := view.Message(l.Text(i18n.TasksIntroDescription), view.Colors.SecondaryInk)
	if !p.tasksAllClear() {
		return description
	}
	status := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(ui.Space6)}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return ui.LayoutGlyph(gtx, lucide.CircleCheck, 16, view.Colors.Success)
			}),
			layout.Rigid(view.Body(ui.TextCaption, l.Text(i18n.TasksIntroAllClear), view.Colors.Success)))
	}
	return func(gtx layout.Context) layout.Dimensions {
		if gtx.Constraints.Max.X >= gtx.Dp(tasksIntroWide) {
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(ui.Space16)}.Layout(gtx,
				layout.Flexed(1, description), layout.Rigid(status))
		}
		return (ui.Column{Gap: ui.Space6}).Layout(gtx, ui.Rigid(description), ui.Rigid(status))
	}
}
