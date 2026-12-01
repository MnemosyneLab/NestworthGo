package desktop

import (
	"context"
	"fmt"
	"image"
	"strconv"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/assistant"
	"github.com/waltwang/nestworth-go/internal/format"
	"github.com/waltwang/nestworth-go/internal/settings"
)

var aiUsageGroupOptions = [...]settingOption{
	{ID: "day", label: i18n.AISettingsUsageDay},
	{ID: "conversation", label: i18n.AISettingsUsageConversation},
	{ID: "model", label: i18n.AISettingsUsageModel},
	{ID: "kind", label: i18n.AISettingsUsageKind},
}

type settingsAIUsage struct {
	epoch  string
	query  assistant.UsageQuery
	asked  assistant.UsageQuery
	read   <-chan historyResult[assistant.UsageReport]
	cancel context.CancelFunc
	report *assistant.UsageReport
	failed bool

	from, to            ui.DatePicker
	model, conversation ui.Select
	timezone            ui.Select
	groups              [len(aiUsageGroupOptions)]widget.Clickable
	clear, refresh      widget.Clickable
	expanded            map[string]bool
	rowButtons          map[string]*widget.Clickable
	prices              widget.Clickable
	showPrices          bool
	priceLinks          map[int]*widget.Clickable
	linkRead            <-chan historyResult[struct{}]
	linkFailed          bool
}

func (u *settingsAIUsage) leave() {
	if u.cancel != nil {
		u.cancel()
	}
	// Outstanding results belong to this visit, not the next one.
	*u = settingsAIUsage{}
}

func (u *settingsAIUsage) update() {
	select {
	case response := <-u.read:
		u.read = nil
		if u.cancel != nil {
			u.cancel()
			u.cancel = nil
		}
		u.report, u.failed = &response.value, response.err != nil
	default:
	}
	select {
	case response := <-u.linkRead:
		u.linkRead, u.linkFailed = nil, response.err != nil
	default:
	}
}

func (u *settingsAIUsage) request(prefs *preferenceState, runtime *assistant.Runtime) {
	if prefs.ctx.Err() != nil {
		return
	}
	if u.cancel != nil {
		u.cancel()
	}
	ctx, cancel := context.WithCancel(prefs.ctx)
	u.cancel = cancel
	epoch, query := u.epoch, u.query
	u.asked = query
	u.failed = false
	u.read = runHistoryRead(&prefs.workers, prefs.invalidate, func() (assistant.UsageReport, error) {
		return runtime.Usage(ctx, epoch, query)
	})
}

func (u *settingsAIUsage) layout(gtx layout.Context, view ui.View, prefs *preferenceState, runtime *assistant.Runtime, epoch string) layout.Dimensions {
	if u.epoch != epoch {
		u.leave()
		u.epoch = epoch
		u.query = assistant.UsageQuery{Timezone: prefs.systemTimezone, GroupBy: aiUsageGroupOptions[0].ID}
		if u.query.Timezone == "" {
			u.query.Timezone = time.UTC.String()
		}
	}
	l := view.Language
	if u.refresh.Clicked(gtx) || u.query != u.asked {
		u.request(prefs, runtime)
	}
	return settingsFlow(gtx, view, ui.Space12,
		func(gtx layout.Context, view ui.View) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(ui.Space8)}.Layout(gtx,
				layout.Flexed(1, view.Body(ui.TextHeading, l.Text(i18n.AISettingsUsageTitle), view.Colors.Ink)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if u.read != nil {
						gtx = gtx.Disabled()
					}
					return view.ButtonOf(&u.refresh, ui.ButtonSpec{Variant: ui.ButtonOutline, Size: ui.ButtonSmall, Title: l.Text(i18n.AISettingsUsageRefresh)})(gtx)
				}))
		},
		func(gtx layout.Context, view ui.View) layout.Dimensions {
			return u.filters(gtx, view, prefs)
		},
		func(gtx layout.Context, view ui.View) layout.Dimensions {
			switch {
			case u.read != nil || u.query != u.asked:
				return view.Message(l.Text(i18n.AISettingsUsageLoading), view.Colors.SecondaryInk)(gtx)
			case u.failed || u.report == nil || !u.report.Available:
				return view.Message(l.Text(i18n.AISettingsUsageUnavailable), view.Colors.ErrorInk)(gtx)
			default:
				return u.results(gtx, view, prefs)
			}
		},
		func(gtx layout.Context, view ui.View) layout.Dimensions {
			return view.Message(l.Text(i18n.AISettingsUsageCoverage), view.Colors.SecondaryInk)(gtx)
		},
		func(gtx layout.Context, view ui.View) layout.Dimensions {
			return view.Message(l.Text(i18n.AISettingsUsageCostBasis), view.Colors.SecondaryInk)(gtx)
		})
}

func (u *settingsAIUsage) change(gtx layout.Context, field *string, value string) {
	if *field != value {
		*field = value
		u.expanded = nil
		gtx.Execute(op.InvalidateCmd{})
	}
}

func (u *settingsAIUsage) filters(gtx layout.Context, view ui.View, prefs *preferenceState) layout.Dimensions {
	l := view.Language
	loc := time.UTC
	if u.query.Timezone == prefs.systemTimezone && prefs.systemLocation != nil {
		loc = prefs.systemLocation
	}
	today := gtx.Now.In(loc).Format(time.DateOnly)
	models := []ui.Choice{{Label: l.Text(i18n.AISettingsUsageAllModels)}}
	conversations := []ui.Choice{{Label: l.Text(i18n.AISettingsUsageAllConversations)}}
	if u.report != nil {
		for _, id := range u.report.Models {
			models = append(models, ui.Choice{ID: id, Label: id})
		}
		for i, c := range u.report.Conversations {
			label := c.Label
			if c.Deleted {
				label = fmt.Sprintf("%s %d", l.Text(i18n.AISettingsUsageDeleted), i+1)
			}
			conversations = append(conversations, ui.Choice{ID: c.Key, Label: label})
		}
	}
	options := []func(layout.Context, ui.View) layout.Dimensions{
		func(gtx layout.Context, view ui.View) layout.Dimensions {
			u.from.Layout(gtx, view, ui.PickerField{Label: i18n.AISettingsUsageFrom, Origin: view.Origin, Disabled: !gtx.Enabled()},
				ui.DateOptions{Today: today, Max: u.query.To, Clearable: true, Format: view.DateFormat, WeekStart: time.Monday},
				u.query.From, func(value string) { u.change(gtx, &u.query.From, value) })
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.PickerHeight))}
		},
		func(gtx layout.Context, view ui.View) layout.Dimensions {
			u.to.Layout(gtx, view, ui.PickerField{Label: i18n.AISettingsUsageTo, Origin: view.Origin, Disabled: !gtx.Enabled()},
				ui.DateOptions{Today: today, Min: u.query.From, Clearable: true, Format: view.DateFormat, WeekStart: time.Monday},
				u.query.To, func(value string) { u.change(gtx, &u.query.To, value) })
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.PickerHeight))}
		},
		func(gtx layout.Context, view ui.View) layout.Dimensions {
			return aiUsagePicker(gtx, view, &u.conversation, i18n.AISettingsUsageConversation, conversations, u.query.ConversationID, func(value string) { u.change(gtx, &u.query.ConversationID, value) })
		},
		func(gtx layout.Context, view ui.View) layout.Dimensions {
			return aiUsagePicker(gtx, view, &u.model, i18n.AISettingsUsageModel, models, u.query.Model, func(value string) { u.change(gtx, &u.query.Model, value) })
		},
	}
	return settingsFlow(gtx, view, ui.Space12,
		func(gtx layout.Context, view ui.View) layout.Dimensions {
			return (ui.Grid{MinColumn: 168, Gap: ui.Space8, MaxColumns: 4}).Layout(gtx, view, len(options), func(gtx layout.Context, view ui.View, i int) layout.Dimensions {
				return options[i](gtx, view)
			})
		},
		func(gtx layout.Context, view ui.View) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(ui.Space4)}.Layout(gtx,
				layout.Rigid(view.Body(ui.TextLabel, l.Text(i18n.AISettingsUsageGroup), view.Colors.Ink)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return view.TabTrack(gtx, len(aiUsageGroupOptions), func(gtx layout.Context, i int) layout.Dimensions {
						option := aiUsageGroupOptions[i]
						if u.groups[i].Clicked(gtx) {
							u.change(gtx, &u.query.GroupBy, option.ID)
						}
						return view.TabSegment(&u.groups[i], l.Text(option.label), option.ID == u.query.GroupBy)(gtx)
					})
				}))
		},
		func(gtx layout.Context, view ui.View) layout.Dimensions {
			zone := prefs.systemTimezone
			if zone == "" {
				zone = time.UTC.String()
			}
			zones := []ui.Choice{{ID: zone, Label: zone}}
			if zone != time.UTC.String() {
				zones = append(zones, ui.Choice{ID: time.UTC.String(), Label: time.UTC.String()})
			}
			if u.query.Timezone != zone && u.query.Timezone != time.UTC.String() {
				zones = append(zones, ui.Choice{ID: u.query.Timezone, Label: u.query.Timezone})
			}
			gtx = ui.LimitWidth(gtx, 208)
			return aiUsagePicker(gtx, view, &u.timezone, i18n.AISettingsUsageTimezone, zones, u.query.Timezone, func(value string) { u.change(gtx, &u.query.Timezone, value) })
		},
		func(gtx layout.Context, view ui.View) layout.Dimensions {
			filtered := u.query.From != "" || u.query.To != "" || u.query.Model != "" || u.query.ConversationID != ""
			if filtered && u.clear.Clicked(gtx) {
				u.query.From, u.query.To, u.query.Model, u.query.ConversationID = "", "", "", ""
				u.expanded = nil
				gtx.Execute(op.InvalidateCmd{})
			}
			if !filtered {
				gtx = gtx.Disabled()
			}
			return view.ButtonOf(&u.clear, ui.ButtonSpec{Variant: ui.ButtonGhost, Title: l.Text(i18n.AISettingsUsageClear)})(gtx)
		})
}

func aiUsagePicker(gtx layout.Context, view ui.View, field *ui.Select, label i18n.MessageID, items []ui.Choice, value string, change func(string)) layout.Dimensions {
	field.Layout(gtx, view, ui.PickerField{Label: label, Origin: view.Origin, Disabled: !gtx.Enabled()}, ui.SelectOptions{Items: items}, value, change)
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.PickerHeight))}
}

func (u *settingsAIUsage) groupLabel(l i18n.Language, g assistant.UsageGroup) string {
	switch u.query.GroupBy {
	case "kind":
		switch g.Label {
		case "conversation":
			return l.Text(i18n.AISettingsUsageConversation)
		case "title":
			return l.Text(i18n.AISettingsUsageTitleKind)
		case "transcription":
			return l.Text(i18n.AISettingsUsageTranscription)
		}
	case "conversation":
		if g.Deleted {
			for i, c := range u.report.Conversations {
				if c.Key == g.Key {
					return fmt.Sprintf("%s %d", l.Text(i18n.AISettingsUsageDeleted), i+1)
				}
			}
			return l.Text(i18n.AISettingsUsageDeleted)
		}
		if g.Label == "" {
			return l.Text(i18n.AISettingsUsageUnassigned)
		}
	}
	return g.Label
}

func (u *settingsAIUsage) results(gtx layout.Context, view ui.View, prefs *preferenceState) layout.Dimensions {
	l, report := view.Language, u.report
	rows := make([]func(layout.Context, ui.View) layout.Dimensions, 0, len(report.Groups)+5)
	if report.Total.Calls == 0 {
		rows = append(rows, func(gtx layout.Context, view ui.View) layout.Dimensions {
			return view.Message(l.Text(i18n.AISettingsUsageEmpty), view.Colors.SecondaryInk)(gtx)
		})
	}
	rows = append(rows, func(gtx layout.Context, view ui.View) layout.Dimensions {
		return aiUsageNumbers(gtx, view, report.Total)
	})
	if report.Incomplete {
		rows = append(rows, func(gtx layout.Context, view ui.View) layout.Dimensions {
			return view.Message(l.Text(i18n.AISettingsUsageIncomplete), view.Colors.ErrorInk)(gtx)
		})
	}
	if u.expanded == nil {
		u.expanded = make(map[string]bool)
	}
	if u.rowButtons == nil {
		u.rowButtons = make(map[string]*widget.Clickable)
	}
	for _, group := range report.Groups {
		g := group
		if u.rowButtons[g.Key] == nil {
			u.rowButtons[g.Key] = &widget.Clickable{}
		}
		button := u.rowButtons[g.Key]
		rows = append(rows, func(gtx layout.Context, view ui.View) layout.Dimensions {
			if button.Clicked(gtx) {
				u.expanded[g.Key] = !u.expanded[g.Key]
			}
			name := fmt.Sprintf("%s · %s", u.groupLabel(l, g), fmt.Sprintf(l.Text(i18n.AISettingsUsageRequestCount), g.Total.Calls))
			children := []func(layout.Context, ui.View) layout.Dimensions{
				func(gtx layout.Context, view ui.View) layout.Dimensions {
					return view.ButtonOf(button, ui.ButtonSpec{Variant: ui.ButtonOutline, Title: name, Fill: true, Toggle: true, Selected: u.expanded[g.Key]})(gtx)
				},
			}
			if u.expanded[g.Key] {
				children = append(children, func(gtx layout.Context, view ui.View) layout.Dimensions {
					return aiUsageNumbers(gtx, view, g.Total)
				})
			}
			return settingsFlow(gtx, view, ui.Space8, children...)
		})
	}
	if len(report.Prices) > 0 {
		rows = append(rows, func(gtx layout.Context, view ui.View) layout.Dimensions {
			return u.priceBasis(gtx, view, prefs)
		})
	}
	return settingsFlow(gtx, view, ui.Space8, rows...)
}

// Preserve exact values from the shared usage report. Unknown values stay
// unknown, and partial totals explicitly identify their limited coverage.
func aiUsageValue(view ui.View, value string, missing, calls int) string {
	l := view.Language
	if calls == 0 || missing >= calls {
		return l.Text(i18n.AISettingsUsageUnknown)
	}
	value = format.ExactDecimal(value, settings.Settings{DecimalSeparator: view.DecimalSeparator, GroupingSeparator: view.GroupingSeparator})
	if missing > 0 {
		value += " · " + l.Text(i18n.AISettingsUsagePartial)
	}
	return value
}
func aiUsageNumbers(gtx layout.Context, view ui.View, total assistant.UsageTotal) layout.Dimensions {
	l := view.Language
	cost := func(value string, missing int) string {
		// The label already identifies USD; present the exact available
		// decimal instead of rounding minute/token charges to cents.
		return aiUsageValue(view, value, missing, total.Calls)
	}
	count := func(n int64, missing int) string {
		return aiUsageValue(view, strconv.FormatInt(n, 10), missing, total.Calls)
	}
	rows := []struct {
		label i18n.MessageID
		value string
	}{
		{i18n.AISettingsUsageCost, cost(total.EstimatedUSD, total.UnpricedCalls)},
		{i18n.AISettingsUsageTokens, count(total.Tokens, total.MissingTokens)},
		{i18n.AISettingsUsageCalls, strconv.Itoa(total.Calls)},
		{i18n.AISettingsUsageInput, count(total.Input, total.MissingInput)},
		{i18n.AISettingsUsageOutput, count(total.Output, total.MissingOutput)},
		{i18n.AISettingsUsageCached, count(total.CachedInput, total.MissingCached)},
		{i18n.AISettingsUsageCacheWrite, count(total.CacheWrite, total.MissingWrite)},
		{i18n.AISettingsUsageReasoning, count(total.Reasoning, total.MissingReasoning)},
	}
	if total.AudioCalls > 0 {
		rows = append(rows, struct {
			label i18n.MessageID
			value string
		}{i18n.AISettingsUsageAudio, aiUsageValue(view, total.AudioSeconds, total.MissingAudio, total.AudioCalls)})
	}
	children := []func(layout.Context, ui.View) layout.Dimensions{
		func(gtx layout.Context, view ui.View) layout.Dimensions {
			return (ui.Grid{MinColumn: 160, Gap: ui.Space8, MaxColumns: 3}).Layout(gtx, view, 3, func(gtx layout.Context, view ui.View, i int) layout.Dimensions {
				return view.Surface(gtx, ui.SurfaceSpec{Fill: view.Colors.PageBackground}, func(gtx layout.Context) layout.Dimensions {
					return layout.UniformInset(ui.Space12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(ui.Space4)}.Layout(gtx,
							layout.Rigid(view.Body(ui.TextCaption, l.Text(rows[i].label), view.Colors.SecondaryInk)),
							layout.Rigid(view.Body(ui.TextHeading, rows[i].value, view.Colors.Ink)))
					})
				})
			})
		},
		func(gtx layout.Context, view ui.View) layout.Dimensions {
			return view.Body(ui.TextLabel, l.Text(i18n.AISettingsUsageBreakdown), view.Colors.Ink)(gtx)
		},
	}
	for _, row := range rows[3:] {
		r := row
		children = append(children, func(gtx layout.Context, view ui.View) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(ui.Space8)}.Layout(gtx,
				layout.Flexed(1, view.Body(ui.TextCaption, l.Text(r.label), view.Colors.SecondaryInk)),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.E.Layout(gtx, view.Body(ui.TextLabel, r.value, view.Colors.Ink))
				}))
		})
	}
	if total.PricedCalls > 0 {
		children = append(children, func(gtx layout.Context, view ui.View) layout.Dimensions {
			return view.Message(fmt.Sprintf(l.Text(i18n.AISettingsUsageCacheCosts), cost(total.CachedUSD, total.UnpricedCalls), cost(total.CacheWriteUSD, total.UnpricedCalls)), view.Colors.SecondaryInk)(gtx)
		})
	}
	if total.UnpricedCalls > 0 {
		children = append(children, func(gtx layout.Context, view ui.View) layout.Dimensions {
			return view.Message(fmt.Sprintf(l.Text(i18n.AISettingsUsageUnpriced), total.UnpricedCalls), view.Colors.SecondaryInk)(gtx)
		})
	}
	if total.Failed > 0 || total.Pending > 0 {
		children = append(children, func(gtx layout.Context, view ui.View) layout.Dimensions {
			return view.Message(fmt.Sprintf(l.Text(i18n.AISettingsUsageOutcomes), total.Failed, total.Pending), view.Colors.SecondaryInk)(gtx)
		})
	}
	return settingsFlow(gtx, view, ui.Space8, children...)
}

func (u *settingsAIUsage) priceBasis(gtx layout.Context, view ui.View, prefs *preferenceState) layout.Dimensions {
	l := view.Language
	if u.prices.Clicked(gtx) {
		u.showPrices = !u.showPrices
	}
	rows := []layout.FlexChild{layout.Rigid(view.ButtonOf(&u.prices, ui.ButtonSpec{Variant: ui.ButtonGhost, Title: l.Text(i18n.AISettingsUsagePrices), Toggle: true, Selected: u.showPrices}))}
	if u.showPrices {
		if u.priceLinks == nil {
			u.priceLinks = make(map[int]*widget.Clickable)
		}
		for i, price := range u.report.Prices {
			p := price
			if u.priceLinks[i] == nil {
				u.priceLinks[i] = &widget.Clickable{}
			}
			link := u.priceLinks[i]
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				rates := fmt.Sprintf(l.Text(i18n.AISettingsUsageTokenRates), p.Input, p.Cached, p.Write30m, p.Write12h, p.Output)
				if p.PerMinute != "" {
					rates = fmt.Sprintf(l.Text(i18n.AISettingsUsageMinuteRate), p.PerMinute)
				}
				if u.linkRead == nil && link.Clicked(gtx) {
					u.linkRead = runHistoryRead(&prefs.workers, prefs.invalidate, func() (struct{}, error) {
						return struct{}{}, openNativeURL(p.Source)
					})
				}
				return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(ui.Space4)}.Layout(gtx,
					layout.Rigid(view.Body(ui.TextCaption, fmt.Sprintf("%s · %s · %s", p.Model, p.ServiceTier, p.Version), view.Colors.SecondaryInk)),
					layout.Rigid(view.Message(rates, view.Colors.SecondaryInk)),
					layout.Rigid(view.ButtonOf(link, ui.ButtonSpec{Variant: ui.ButtonLink, Title: p.VerifiedAt, Description: p.Source})))
			}))
		}
		if u.linkFailed {
			rows = append(rows, layout.Rigid(view.Message(l.Text(i18n.AISettingsUsageLinkError), view.Colors.ErrorInk)))
		}
	}
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(ui.Space8)}.Layout(gtx, rows...)
}
