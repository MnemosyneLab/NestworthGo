package desktop

import (
	"fmt"
	"image"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui/lucide"
	"github.com/waltwang/nestworth-go/internal/domain"
)

const (
	returnFilterMinColumn    unit.Dp = 155
	returnFilterActionsWidth unit.Dp = 224
)

var returnDateCopy = analysisDateCopy{
	presets: [len(analysisDatePresets)]i18n.MessageID{
		i18n.ReturnShortcutDay, i18n.ReturnShortcutWeek, i18n.ReturnShortcutMonth,
		i18n.ReturnShortcutQuarter, i18n.ReturnShortcutHalfYear, i18n.ReturnShortcutYear,
		i18n.ReturnShortcutAll,
	},
	previous: i18n.ReturnPreviousPeriod,
	next:     i18n.ReturnNextPeriod,
}

type returnFilterLayout struct {
	baseCurrency domain.CurrencyCode
	compact      bool
}

func (f returnFilterLayout) baseLabel(l i18n.Language) string {
	currency := f.baseCurrency.String()
	if currency == "" {
		currency = "—"
	}
	return fmt.Sprintf(l.Text(i18n.ReturnFilterBase), currency)
}

func (c *analysisFilterControls) returnCashFilter(l i18n.Language, selection analysisSelection, set func(analysisSelection)) analysisFilterField {
	include, exclude := strconv.FormatBool(false), strconv.FormatBool(true)
	choices := []ui.Choice{
		{ID: include, Label: l.Text(i18n.ReturnFilterCashYes)},
		{ID: exclude, Label: l.Text(i18n.ReturnFilterCashNo)},
	}
	return analysisSelect(&c.returnCash, i18n.AnalysisCash, choices, strconv.FormatBool(selection.excludeCash), false, func(value string) {
		next := c.selection
		next.excludeCash = value == exclude
		set(next)
	})
}

func (c *analysisFilterControls) layoutReturnFilters(gtx layout.Context, view ui.View, style returnFilterLayout, refs analysisReferences, selection analysisSelection,
	primary, additional []analysisFilterField, window analysisDateWindow, earliest, latest string, set func(analysisSelection)) layout.Dimensions {
	padding, rowGap := ui.Space16, ui.Space12
	if style.compact {
		padding, rowGap = ui.Space12, ui.Space8
	}
	return view.Card(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(padding).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			view.Origin = view.Origin.Add(image.Pt(gtx.Dp(padding), gtx.Dp(padding)))
			width := gtx.Constraints.Max.X
			gap := gtx.Dp(rowGap)
			drawFields := func(fields []analysisFilterField, rowWidth, offset int) layout.Dimensions {
				return ui.Place(gtx, view, image.Pt(0, offset), rowWidth, func(gtx layout.Context, view ui.View) layout.Dimensions {
					return (ui.Grid{MinColumn: returnFilterMinColumn, Gap: ui.Space12, MaxColumns: 4, Balanced: true}).Layout(gtx, view, len(fields),
						func(gtx layout.Context, view ui.View, index int) layout.Dimensions { return fields[index](gtx, view) })
				})
			}
			actionsWidth := min(width, gtx.Dp(returnFilterActionsWidth))
			primaryWidth := width
			actionsX := width - actionsWidth
			minFieldsWidth := len(primary)*gtx.Dp(returnFilterMinColumn) + max(0, len(primary)-1)*gtx.Dp(ui.Space12)
			if actionsX-gap >= minFieldsWidth {
				primaryWidth = actionsX - gap
			}
			fields := drawFields(primary, primaryWidth, 0)
			actionsY := fields.Size.Y + gap
			if primaryWidth != width {
				actionsY = max(0, fields.Size.Y-gtx.Dp(ui.ControlSmall))
			} else {
				actionsX = 0
			}
			actions := ui.Place(gtx, view, image.Pt(actionsX, actionsY), actionsWidth, c.layoutReturnFilterActions)
			offset := max(fields.Size.Y, actionsY+actions.Size.Y)
			if earliest <= latest {
				c.shortcuts.showRange = true
				c.shortcuts.copy = &returnDateCopy
				dims := ui.Place(gtx, view, image.Pt(0, offset+gap), width, func(gtx layout.Context, view ui.View) layout.Dimensions {
					return c.shortcuts.layout(gtx, view, window, earliest, latest, func(window analysisDateWindow) {
						next := c.selection
						next.from, next.to = window.from, window.to
						set(next)
					})
				})
				offset += gap + dims.Size.Y
			}
			rule := ui.Place(gtx, view, image.Pt(0, offset+gap), width, func(gtx layout.Context, view ui.View) layout.Dimensions {
				return view.Hairline(gtx)
			})
			offset += gap + rule.Size.Y
			more := ui.Place(gtx, view, image.Pt(0, offset+gap), width, func(gtx layout.Context, view ui.View) layout.Dimensions {
				return c.layoutReturnFilterDisclosure(gtx, view, style, refs, selection)
			})
			offset += gap + more.Size.Y
			if len(additional) != 0 {
				widgets := c.chipWidgets(view, refs, selection)
				if len(widgets) != 0 {
					widgets = append(widgets, view.ButtonOf(&c.clear, ui.ButtonSpec{
						Variant: ui.ButtonGhost, Size: ui.ButtonSmall, Title: view.Language.Text(i18n.AnalysisClearAdditional),
					}))
					chips := ui.Place(gtx, view, image.Pt(0, offset+gap), width, func(gtx layout.Context, _ ui.View) layout.Dimensions {
						return (ui.Wrap{Gap: ui.Space8}).Layout(gtx, len(widgets), func(gtx layout.Context, index int) layout.Dimensions {
							return widgets[index](gtx)
						})
					})
					offset += gap + chips.Size.Y
				}
				offset += gap + drawFields(additional, width, offset+gap).Size.Y
			}
			return layout.Dimensions{Size: image.Pt(width, offset)}
		})
	})
}

func (c *analysisFilterControls) layoutReturnFilterActions(gtx layout.Context, view ui.View) layout.Dimensions {
	l := view.Language
	gtx.Constraints.Min = image.Point{}
	gtx.Constraints.Max.X = max(0, gtx.Constraints.Max.X-gtx.Dp(ui.ControlCompact+ui.Space8))
	reset := view.ButtonOf(&c.reset, ui.ButtonSpec{Variant: ui.ButtonOutline, Size: ui.ButtonSmall, Title: l.Text(i18n.ReturnFilterReset)})(gtx)
	buttonAt := image.Pt(reset.Size.X+gtx.Dp(ui.Space8), 0)
	helper := ui.Place(gtx, view, buttonAt, gtx.Dp(ui.ControlCompact), func(gtx layout.Context, view ui.View) layout.Dimensions {
		if view.Overlay != nil && gtx.Enabled() {
			bounds := image.Rectangle{Min: view.Origin, Max: view.Origin.Add(image.Pt(gtx.Dp(ui.ControlCompact), gtx.Dp(ui.ControlCompact)))}
			view.RegisterPopover(gtx, &c.roundingHelp, bounds, ui.Popover{
				Body: view.Message(l.Text(i18n.ReturnFilterRoundingHelp), view.Colors.Ink),
			})
		}
		return view.ButtonOf(&c.roundingHelp, ui.ButtonSpec{
			Variant: ui.ButtonGhost, Size: ui.ButtonCompact, Icon: lucide.Info, Name: l.Text(i18n.ReturnFilterRounding),
		})(gtx)
	})
	return layout.Dimensions{Size: image.Pt(buttonAt.X+helper.Size.X, max(reset.Size.Y, helper.Size.Y))}
}

func (c *analysisFilterControls) layoutReturnFilterDisclosure(gtx layout.Context, view ui.View, style returnFilterLayout, refs analysisReferences, selection analysisSelection) layout.Dimensions {
	l := view.Language
	basis := style.baseLabel(l)
	if selection.valuation == domain.ValuationNative {
		basis = l.Text(i18n.ReturnFilterNative)
	}
	cash := i18n.ReturnFilterCashYes
	if selection.excludeCash {
		cash = i18n.ReturnFilterCashNo
	}
	parts := []string{basis, l.Text(cash)}
	for _, label := range analysisChipLabels(l, refs, selection) {
		if label != "" {
			parts = append(parts, label)
		}
	}
	name, summary := l.Text(i18n.AnalysisMoreFilters), strings.Join(parts, " · ")
	icon := lucide.ChevronRight
	if c.expanded {
		icon = lucide.ChevronDown
	}
	return view.ButtonOf(&c.more, ui.ButtonSpec{
		Variant: ui.ButtonGhost, Size: ui.ButtonSmall, Name: name, Description: summary, Toggle: true, Selected: c.expanded,
		Content: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(ui.Space8)}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return ui.LayoutGlyph(gtx, icon, ui.Space16, view.Colors.SecondaryInk)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return view.Line(gtx, ui.TextLabel, name, view.Colors.Ink)
				}),
				layout.Flexed(1, view.Body(ui.TextCaption, summary, view.Colors.SecondaryInk)),
			)
		},
	})(gtx)
}
