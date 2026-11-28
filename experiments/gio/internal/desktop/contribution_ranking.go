package desktop

import (
	"cmp"
	"fmt"
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui/charts"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
)

type contributionDirection int

const (
	contributionLargest contributionDirection = iota
	contributionPositive
	contributionNegative
)

var contributionDirections = [...]i18n.MessageID{
	i18n.RankingLargest, i18n.RankingPositiveOnly, i18n.RankingNegativeOnly,
}

type contributionRanking struct {
	direction contributionDirection
	limit     int
	tabs      [3]widget.Clickable
	count     ui.Select
	search    ui.SearchField
	chart     charts.BarChart
}

func rankedContributionRows(rows []application.ContributionRow, direction contributionDirection, limit int) []application.ContributionRow {
	ranked := make([]application.ContributionRow, 0, len(rows))
	for _, row := range rows {
		if row.Amount == nil {
			continue
		}
		sign := row.Amount.Amount().Sign()
		if direction == contributionPositive && sign <= 0 || direction == contributionNegative && sign >= 0 {
			continue
		}
		ranked = append(ranked, row)
	}
	slices.SortFunc(ranked, func(a, b application.ContributionRow) int {
		if n := b.Amount.Amount().Abs().Cmp(a.Amount.Amount().Abs()); n != 0 {
			return n
		}
		return cmp.Compare(a.Key, b.Key)
	})
	if limit > 0 && limit < len(ranked) {
		ranked = ranked[:limit]
	}
	return ranked
}

func (p *returnAnalysisPage) layoutContribution(gtx layout.Context, view ui.View, data application.ContributionResult) layout.Dimensions {
	l := view.Language
	basis := returnValuationContext{valuation: p.current.query.Valuation, forced: data.ValuationForced}
	if data.Summary.Total != nil {
		basis.currency = data.Summary.Total.Currency()
	} else {
		for _, row := range data.Rows {
			if row.Amount != nil {
				basis.currency = row.Amount.Currency()
				break
			}
		}
	}
	const gap = ui.Space12
	origin := view.Origin
	rigid := func(body func(layout.Context, ui.View) layout.Dimensions) ui.ColumnChild {
		return ui.Rigid(func(gtx layout.Context) layout.Dimensions {
			row := view
			row.Origin = origin
			dims := body(gtx, row)
			origin.Y += dims.Size.Y + gtx.Dp(gap)
			return dims
		})
	}
	return (ui.Column{Gap: gap, MinFill: 310}).Layout(gtx,
		rigid(func(gtx layout.Context, view ui.View) layout.Dimensions {
			return returnValuationLabel(view, i18n.RankingValuation, basis)(gtx)
		}),
		rigid(func(gtx layout.Context, view ui.View) layout.Dimensions {
			return contributionSummary(view, data.Summary)(gtx)
		}),
		rigid(func(gtx layout.Context, view ui.View) layout.Dimensions {
			return p.layoutRankedContributions(gtx, view, data)
		}),
		rigid(p.contributionDetailsHeader),
		rigid(func(gtx layout.Context, view ui.View) layout.Dimensions {
			return contributionHeadings(view, data)(gtx)
		}),
		ui.Fill(func(gtx layout.Context) layout.Dimensions {
			search := strings.ToLower(strings.TrimSpace(p.output.ranking.search.Field.Text()))
			details := make([]application.ContributionRow, 0, len(data.Rows))
			for _, row := range data.Rows {
				if strings.Contains(strings.ToLower(p.contributionName(l, data.GroupBy, row)), search) {
					details = append(details, row)
				}
			}
			if len(details) == 0 {
				return view.Message(l.Text(i18n.RankingNoMatches), view.Colors.SecondaryInk)(gtx)
			}
			if p.output.rankButtons == nil {
				p.output.rankButtons = make(map[string]*widget.Clickable)
			}
			return analysisResultList(gtx, view, &p.output.list, l.Text(i18n.RankingDetails), len(details), func(gtx layout.Context, index int) layout.Dimensions {
				row := details[index]
				return p.contributionButton(gtx, view, data, row, portfolioButton(p.output.rankButtons, row.Key))
			})
		}))
}

func (p *returnAnalysisPage) contributionDetailsHeader(gtx layout.Context, view ui.View) layout.Dimensions {
	l := view.Language
	search := &p.output.ranking.search
	search.Field.Editor.SingleLine = true
	search.Field.Editor.PaintSelectionWhenUnfocused = true
	const searchWidth, sortWidth, headingWidth = 188, 215, 152
	const gap = ui.Space8
	fields := func(gtx layout.Context, view ui.View) layout.Dimensions {
		w := gtx.Constraints.Max.X
		searchField := func(gtx layout.Context, view ui.View) layout.Dimensions {
			return search.LayoutCompact(gtx, view, i18n.RankingSearch, i18n.RankingSearch, func(string) {
				p.output.list.Position = layout.Position{}
				gtx.Execute(op.InvalidateCmd{})
			})
		}
		sort := p.contributionSortControl(l)
		if w < gtx.Dp(searchWidth+sortWidth+gap) {
			field := ui.Place(gtx, view, image.Point{}, min(w, gtx.Dp(searchWidth)), searchField)
			control := ui.Place(gtx, view, image.Pt(0, field.Size.Y+gtx.Dp(gap)), min(w, gtx.Dp(sortWidth)), sort)
			return layout.Dimensions{Size: image.Pt(w, field.Size.Y+gtx.Dp(gap)+control.Size.Y)}
		}
		ui.Place(gtx, view, image.Pt(0, gtx.Dp(ui.PickerHeight-ui.ControlDefault)), gtx.Dp(searchWidth), searchField)
		control := ui.Place(gtx, view, image.Pt(gtx.Dp(searchWidth+gap), 0), gtx.Dp(sortWidth), sort)
		return layout.Dimensions{Size: image.Pt(w, control.Size.Y)}
	}
	heading := func(gtx layout.Context, view ui.View) layout.Dimensions {
		return view.Body(ui.TextHeading, l.Text(i18n.RankingDetails), view.Colors.Ink)(gtx)
	}
	width := gtx.Constraints.Max.X
	tools := gtx.Dp(searchWidth + sortWidth + gap)
	if width >= tools+gtx.Dp(headingWidth+gap) {
		controls := ui.Place(gtx, view, image.Pt(width-tools, 0), tools, fields)
		label := ui.Place(gtx, view, image.Pt(0, gtx.Dp(ui.PickerHeight-ui.ControlDefault+ui.Space8)), width-tools-gtx.Dp(gap), heading)
		return layout.Dimensions{Size: image.Pt(width, max(controls.Size.Y, label.Size.Y+gtx.Dp(ui.PickerHeight-ui.ControlDefault+ui.Space8)))}
	}
	label := ui.Place(gtx, view, image.Point{}, width, heading)
	y := label.Size.Y + gtx.Dp(gap)
	controls := ui.Place(gtx, view, image.Pt(0, y), width, fields)
	return layout.Dimensions{Size: image.Pt(width, y+controls.Size.Y)}
}

func contributionHeadings(view ui.View, data application.ContributionResult) layout.Widget {
	l := view.Language
	group := i18n.AnalysisInstrument
	switch data.GroupBy {
	case application.ContributionGroupAccount:
		group = i18n.AnalysisAccount
	case application.ContributionGroupCurrency:
		group = i18n.AnalysisCurrency
	case application.ContributionGroupAssetClass:
		group = i18n.AnalysisAssetClass
	}
	magnitude := l.Text(i18n.ReturnContribution)
	if data.ReturnType == application.ContributionTotalReturn {
		magnitude += " / " + l.Text(i18n.ReturnRate)
	}
	return labeledRow(view, l.Text(group)+" · "+magnitude, l.Text(group), magnitude, view.Colors.SecondaryInk)
}

func contributionSummary(view ui.View, data application.ContributionSummary) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		labels := [...]i18n.MessageID{i18n.RankingTotal, i18n.RankingPositive, i18n.RankingNegative}
		values := [...]*domain.SignedMoney{data.Total, data.Positive, data.Negative}
		return (ui.Grid{MinColumn: 139, Gap: ui.Space12, MaxColumns: len(labels)}).Layout(gtx, view, len(labels),
			func(gtx layout.Context, view ui.View, index int) layout.Dimensions {
				amount := values[index]
				return view.Card(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.UniformInset(ui.Space12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						rows := []ui.ColumnChild{
							ui.Rigid(view.Body(ui.TextCaption, view.Language.Text(labels[index]), view.Colors.SecondaryInk)),
							ui.Rigid(summaryFigure(view, ui.TextMetricMD, returnSignedMoney(view, amount), contributionInk(view, amount))),
						}
						if data.AmountStatus == application.ReturnAmountPartial && amount != nil {
							rows = append(rows, ui.Rigid(view.Body(ui.TextCaption, view.Language.Text(i18n.OverviewKnownSubtotal), view.Colors.WarningInk)))
						}
						return (ui.Column{Gap: ui.Space4}).Layout(gtx, rows...)
					})
				})
			})
	}
}

func contributionInk(view ui.View, amount *domain.SignedMoney) color.NRGBA {
	if amount == nil {
		return view.Colors.SecondaryInk
	}
	switch amount.Amount().Sign() {
	case 1:
		return view.Colors.Success
	case -1:
		return view.Colors.Destructive
	default:
		return view.Colors.Ink
	}
}

func (p *returnAnalysisPage) layoutRankedContributions(gtx layout.Context, view ui.View, data application.ContributionResult) layout.Dimensions {
	ranking, l := &p.output.ranking, view.Language
	for index := range ranking.tabs {
		if ranking.tabs[index].Clicked(gtx) {
			ranking.direction = contributionDirection(index)
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	limit := ranking.limit
	if limit == 0 {
		limit = 10
	}
	return view.CardPadded(gtx, func(gtx layout.Context) layout.Dimensions {
		padding := gtx.Dp(ui.Space20)
		view.Origin = view.Origin.Add(image.Pt(padding, padding))
		header := func(gtx layout.Context) layout.Dimensions { return ranking.layoutHeader(gtx, view, limit) }
		ranked := rankedContributionRows(data.Rows, ranking.direction, limit)
		count := fmt.Sprintf(l.Text(i18n.RankingVisible), len(ranked), len(data.Rows), len(data.Rows)-len(ranked))
		rows := []ui.ColumnChild{ui.Rigid(header)}
		if data.Status == domain.CompletenessPartial || data.Status == domain.CompletenessUnavailable {
			rows = append(rows, ui.Rigid(view.Body(ui.TextCaption, l.Text(contributionAvailabilityCopy(data.AnalysisAvailability)), view.Colors.WarningInk)))
		}
		if len(ranked) > 0 {
			rows = append(rows, ui.Rigid(p.contributionRankingChart(view, data, ranked)))
		} else {
			rows = append(rows, ui.Rigid(view.Message(l.Text(i18n.RankingNoMatches), view.Colors.SecondaryInk)))
		}
		return (ui.Column{Gap: ui.Space8}).Layout(gtx, append(rows,
			ui.Rigid(view.Body(ui.TextCaption, count, view.Colors.SecondaryInk)),
			ui.Rigid(view.Body(ui.TextCaption, l.Text(i18n.RankingDisplayScope), view.Colors.SecondaryInk)))...)
	})
}

func (r *contributionRanking) layoutHeader(gtx layout.Context, view ui.View, limit int) layout.Dimensions {
	l := view.Language
	heading := func(gtx layout.Context, view ui.View) layout.Dimensions {
		return (ui.Column{Gap: ui.Space4}).Layout(gtx,
			ui.Rigid(view.Body(ui.TextHeading, l.Text(i18n.RankingMain), view.Colors.Ink)),
			ui.Rigid(view.Body(ui.TextCaption, l.Text(i18n.RankingOrderHint), view.Colors.SecondaryInk)))
	}
	direction := func(gtx layout.Context, view ui.View) layout.Dimensions {
		return view.TabTrack(gtx, len(contributionDirections), func(gtx layout.Context, index int) layout.Dimensions {
			return view.TabSegment(&r.tabs[index], l.Text(contributionDirections[index]), r.direction == contributionDirection(index))(gtx)
		})
	}
	count := func(gtx layout.Context, view ui.View) layout.Dimensions {
		items := make([]ui.Choice, 0, 3)
		for _, count := range [...]int{10, 20, -1} {
			label := l.Text(i18n.RankingAll)
			if count > 0 {
				label = fmt.Sprintf(l.Text(i18n.RankingShowCount), count)
			}
			items = append(items, ui.Choice{ID: strconv.Itoa(count), Label: label})
		}
		r.count.Layout(gtx, view, ui.PickerField{Label: i18n.RankingLimit, Origin: view.Origin, HideLabel: true},
			ui.SelectOptions{Items: items}, strconv.Itoa(limit), func(value string) {
				r.limit, _ = strconv.Atoi(value)
				gtx.Execute(op.InvalidateCmd{})
			})
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(ui.ControlDefault))}
	}
	const directionWidth, countWidth, headingWidth = 312, 132, 176
	gap := gtx.Dp(ui.Space8)
	width, limitWidth := gtx.Constraints.Max.X, gtx.Dp(countWidth)
	if width >= gtx.Dp(headingWidth+directionWidth+countWidth)+2*gap {
		x := width - gtx.Dp(directionWidth) - limitWidth - gap
		labels := ui.Place(gtx, view, image.Point{}, x-gap, heading)
		tabs := ui.Place(gtx, view, image.Pt(x, 0), gtx.Dp(directionWidth), direction)
		picker := ui.Place(gtx, view, image.Pt(width-limitWidth, 0), limitWidth, count)
		return layout.Dimensions{Size: image.Pt(width, max(labels.Size.Y, tabs.Size.Y, picker.Size.Y))}
	}
	labels := ui.Place(gtx, view, image.Point{}, width, heading)
	y := labels.Size.Y + gap
	if width >= gtx.Dp(directionWidth+countWidth)+gap {
		tabs := ui.Place(gtx, view, image.Pt(0, y), width-limitWidth-gap, direction)
		picker := ui.Place(gtx, view, image.Pt(width-limitWidth, y), limitWidth, count)
		return layout.Dimensions{Size: image.Pt(width, y+max(tabs.Size.Y, picker.Size.Y))}
	}
	tabs := ui.Place(gtx, view, image.Pt(0, y), width, direction)
	y += tabs.Size.Y + gap
	picker := ui.Place(gtx, view, image.Pt(0, y), min(width, limitWidth), count)
	return layout.Dimensions{Size: image.Pt(width, y+picker.Size.Y)}
}

func (p *returnAnalysisPage) contributionName(l i18n.Language, group application.ContributionGroupBy, row application.ContributionRow) string {
	if group == application.ContributionGroupCurrency {
		return row.Key
	}
	kind, currency, _ := strings.Cut(row.Key, ":")
	if kind == domain.BucketCash {
		name := l.Text(i18n.AnalysisCash)
		if currency != "" {
			name += " · " + currency
		}
		return name
	}
	if group == application.ContributionGroupAssetClass {
		if label := marketInstrumentTypes[domain.InstrumentType(row.Key)]; label != i18n.NoMessage {
			return l.Text(label)
		}
	}
	if name := p.refs.names[row.Key]; name != "" {
		return name
	}
	if row.Label != "" && row.Label != row.Key {
		return row.Label
	}
	return l.Text(i18n.OverviewEvidenceUnavailable)
}

func (p *returnAnalysisPage) contributionButton(gtx layout.Context, view ui.View, data application.ContributionResult, row application.ContributionRow, button *widget.Clickable) layout.Dimensions {
	name := p.contributionName(view.Language, data.GroupBy, row)
	amount := returnSignedMoney(view, row.Amount)
	label, rate := name+" · "+amount, ""
	var warnings []string
	if data.ReturnType == application.ContributionTotalReturn {
		rate = returnRate(view, row.Rate)
		label += " · " + rate
		if row.Coverage.RatedDays < row.Coverage.TotalDays {
			warnings = append(warnings, returnCoverage(view.Language, row.Coverage, application.ReturnDayCoverage{}))
		}
	}
	if row.Status == domain.CompletenessPartial || row.Status == domain.CompletenessUnavailable {
		warnings = append(warnings, view.Language.Text(contributionAvailabilityCopy(row.AnalysisAvailability)))
	}
	note := strings.Join(warnings, " · ")
	if note != "" {
		label += " · " + note
	}
	view.Focus.Watch(gtx, button)
	if gtx.Enabled() && p.returnFocus == button {
		p.returnFocus = nil
		gtx.Execute(key.FocusCmd{Tag: button})
	}
	if button.Clicked(gtx) {
		p.openContribution(row.Key, name, button)
		gtx.Execute(op.InvalidateCmd{})
	}
	return view.ButtonOf(button, ui.ButtonSpec{Name: label, Variant: ui.ButtonGhost, Toggle: true,
		Selected: p.output.selectedKey == row.Key, Fill: true, Content: func(gtx layout.Context) layout.Dimensions {
			identity := func(gtx layout.Context) layout.Dimensions {
				rows := []ui.ColumnChild{ui.Rigid(view.Body(ui.TextLabel, name, view.Colors.Ink))}
				if note != "" {
					rows = append(rows, ui.Rigid(view.Body(ui.TextCaption, note, view.Colors.WarningInk)))
				}
				return (ui.Column{Gap: ui.Space2}).Layout(gtx, rows...)
			}
			columns := []layout.FlexChild{layout.Flexed(1, identity), layout.Rigid(view.Body(ui.TextLabel, amount, contributionInk(view, row.Amount)))}
			if rate != "" {
				columns = append(columns, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					const rateWidth = 62
					gtx.Constraints.Min.X = min(gtx.Constraints.Max.X, gtx.Dp(rateWidth))
					return view.LineEnd(gtx, ui.TextCaption, rate, view.Colors.SecondaryInk)
				}))
			}
			return layout.Flex{Alignment: layout.Middle, Gap: gtx.Dp(ui.Space8)}.Layout(gtx, columns...)
		}})(gtx)
}
