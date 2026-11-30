package desktop

import (
	"fmt"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/assistant"
)

func assistantUsageStamp(c assistant.Conversation) string {
	stamp := c.ID + "/" + c.Updated.String() + "/" + c.TitleSource
	if len(c.Runs) != 0 {
		stamp += "/" + c.Runs[0].ID + "/" + c.Runs[0].State
	}
	return stamp
}
func (a *desktopAssistant) readConversationUsage(out *assistantResult) {
	out.usageRead = true
	// Group by the same offline catalogue as Settings; totals are authoritative
	// usage facts, not calculated from transcript bytes or current prices.
	q := assistant.UsageQuery{Timezone: time.UTC.String(), ConversationID: out.latest.ID, GroupBy: aiUsageGroupOptions[2].ID}
	total, err := a.runtime.Usage(a.ctx, out.status.Epoch, q)
	if err == nil {
		out.usageTotal = &total
	}
	if len(out.latest.Runs) > 0 {
		q.RunID = out.latest.Runs[0].ID
		current, err := a.runtime.Usage(a.ctx, out.status.Epoch, q)
		if err == nil {
			out.usageCurrent = &current
		}
	}
	out.usageStamp = assistantUsageStamp(out.latest)
}
func (a *desktopAssistant) usageLayout(gtx layout.Context, view ui.View) layout.Dimensions {
	l := view.Language
	if a.usageButton.Clicked(gtx) {
		a.usageOpen = !a.usageOpen
		if a.usageOpen {
			a.usageStamp = ""
			a.nextRead = time.Time{}
		}
		gtx.Execute(op.InvalidateCmd{})
	}
	label := l.Text(i18n.AISettingsUsageTitle)
	if a.usageTotal != nil && a.usageTotal.Available {
		label = fmt.Sprintf("%s · %s", label, aiUsageValue(view, fmt.Sprintf("%d", a.usageTotal.Total.Tokens), a.usageTotal.Total.MissingTokens, a.usageTotal.Total.Calls))
	}
	children := []layout.FlexChild{layout.Rigid(view.ButtonOf(&a.usageButton, ui.ButtonSpec{Variant: ui.ButtonOutline, Size: ui.ButtonSmall, Title: label, Toggle: true, Selected: a.usageOpen}))}
	if a.usageOpen {
		if a.usageTotal == nil || !a.usageTotal.Available {
			children = append(children, layout.Rigid(view.Body(ui.TextCaption, l.Text(i18n.AISettingsUsageUnavailable), view.Colors.SecondaryInk)))
		} else {
			if a.usageCurrent != nil && a.usageCurrent.Available {
				children = append(children, layout.Rigid(view.Body(ui.TextLabel, l.Text(i18n.AssistantCurrentUsage), view.Colors.Ink)), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return aiUsageNumbers(gtx, view, a.usageCurrent.Total) }))
			}
			children = append(children, layout.Rigid(view.Body(ui.TextLabel, l.Text(i18n.AssistantConversationUsage), view.Colors.Ink)), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return aiUsageNumbers(gtx, view, a.usageTotal.Total) }))
			if a.usageTotal.Incomplete {
				children = append(children, layout.Rigid(view.Body(ui.TextCaption, l.Text(i18n.AISettingsUsageIncomplete), view.Colors.SecondaryInk)))
			}
			children = append(children, layout.Rigid(view.Body(ui.TextCaption, l.Text(i18n.AISettingsUsageCoverage), view.Colors.SecondaryInk)), layout.Rigid(view.Body(ui.TextCaption, l.Text(i18n.AISettingsUsageCostBasis), view.Colors.SecondaryInk)))
		}
	}
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(6)}.Layout(gtx, children...)
}
