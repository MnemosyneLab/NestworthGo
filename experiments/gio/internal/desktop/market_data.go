package desktop

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/domain"
)

type marketDataReader interface {
	overviewReader
	ListInstruments(context.Context, bool) ([]domain.Instrument, error)
	InstrumentProductOwnership(context.Context) (map[string]string, error)
	CurrentInstrumentQuote(context.Context, domain.InstrumentID) (*domain.InstrumentQuote, error)
	ListFXPreferences(context.Context) ([]domain.FXPreference, error)
	CurrentFXQuote(context.Context, domain.CurrencyCode, domain.CurrencyCode) (*domain.FXQuote, error)
}

type marketTab int

const (
	marketInstruments marketTab = iota
	marketFX
)

type marketDataVisit struct {
	tab    marketTab
	search string
	scroll [2]layout.Position
	focus  healthFindingFocus
}

type marketInstrumentRow struct {
	instrument domain.Instrument
	quote      *domain.InstrumentQuote
}

type marketFXPair struct {
	first, second domain.CurrencyCode
}

type marketFXRow struct {
	pair   marketFXPair
	source domain.QuoteSourceKind
	quote  *domain.FXQuote
}

type marketDataResult struct {
	instruments []marketInstrumentRow
	fx          []marketFXRow
}

type marketInstrumentActions struct {
	details, edit, more widget.Clickable
	expanded            bool
}

type marketDataPage struct {
	ctx                                 context.Context
	reader                              marketDataReader
	invalidate                          func()
	workers                             sync.WaitGroup
	cancel                              context.CancelFunc
	request                             <-chan historyResult[marketDataResult]
	current                             [2]*marketDataResult
	err                                 error
	tab                                 marketTab
	tabs                                [2]widget.Clickable
	search                              ui.SearchField
	focus                               healthFindingFocus
	reload                              widget.Clickable
	health                              widget.Clickable
	healthScan                          healthReportRead
	openHealth                          func(*widget.Clickable)
	list                                [2]widget.List
	manual                              marketManualQuotes
	latest                              marketLatest
	sync                                *dataHealthRepair
	operation                           *marketOperationSheet
	previewSync, syncDetails, retrySync widget.Clickable
	lastSync                            application.SyncRequest
	quoteActions                        map[string]*widget.Clickable
	providerSettings                    widget.Clickable
	openProviderSettings                func(event.Tag)
	quoteHistory                        *marketQuoteHistory
	quoteHistoryReader                  marketQuoteHistoryReader
	quoteHistoryClock                   func() time.Time
	historyActions                      map[string]*widget.Clickable
	fxSourceWriter                      marketFXSourceWriter
	fxSourceDraft                       *marketFXSourceDraft
	fxSourceActions                     map[marketFXPair]*widget.Clickable
	instrumentSources                   marketInstrumentSourceService
	instrumentSource                    *marketInstrumentSourceDraft
	instrumentSourceActions             map[string]*widget.Clickable
	instrumentActions                   map[domain.InstrumentID]*marketInstrumentActions
	addInstrument                       widget.Clickable
	openInstrumentDetails               func(domain.InstrumentID, string, event.Tag)
	openCatalogEditor                   func(domain.Instrument, event.Tag)
	catalogNotice                       i18n.MessageID
	agentReader                         marketAgentReader
	closedDateWriter                    marketClosedDateWriter
	agentEvidence                       *marketAgentEvidence
	agentActions                        map[string]*widget.Clickable

	findingManual, findingHistory, findingHealth widget.Clickable
}

func (p *marketDataPage) enter(visit marketDataVisit) {
	p.healthScan.invalidate()
	p.tab, p.focus = visit.tab, visit.focus
	p.search.Field.Editor.SingleLine = true
	if p.search.Field.Text() != visit.search {
		p.search.Field.Editor.SetText(visit.search)
	}
	for index := range p.list {
		p.list[index].Position = visit.scroll[index]
	}
	p.read()
}

func (p *marketDataPage) visit() marketDataVisit {
	state := marketDataVisit{tab: p.tab, search: p.search.Field.Text(), focus: p.focus}
	for index := range p.list {
		state.scroll[index] = p.list[index].Position
	}
	return state
}

func (p *marketDataPage) leave() {
	p.retireRead()
	p.healthScan.retire()
}

func (p *marketDataPage) retireRead() {
	if p.cancel != nil {
		p.cancel()
	}
	p.cancel, p.request = nil, nil
}

func (p *marketDataPage) read() {
	p.retireRead()
	ctx, cancel := context.WithCancel(p.ctx)
	p.cancel, p.err = cancel, nil
	tab, focus := p.tab, p.focus
	p.request = runHistoryRead(&p.workers, p.invalidate, func() (marketDataResult, error) {
		if tab == marketFX {
			rows, err := readMarketFX(ctx, p.reader)
			if pair := marketFindingFXPair(focus); err == nil && pair != (marketFXPair{}) &&
				!slices.ContainsFunc(rows, func(row marketFXRow) bool { return row.pair == pair }) {
				rows = append(rows, marketFXRow{pair: pair})
			}
			return marketDataResult{fx: rows}, err
		}
		rows, err := readMarketInstruments(ctx, p.reader)
		return marketDataResult{instruments: rows}, err
	})
}

func marketFindingFXPair(focus healthFindingFocus) marketFXPair {
	a, errA := domain.ParseCurrency(focus.currencyA)
	b, errB := domain.ParseCurrency(focus.currencyB)
	if errA != nil || errB != nil {
		return marketFXPair{}
	}
	first, second, err := domain.NormalizeFXPair(a, b)
	if err != nil {
		return marketFXPair{}
	}
	return marketFXPair{first, second}
}

func (p *marketDataPage) update() {
	p.healthScan.update(p.ctx, &p.workers, p.invalidate)
	select {
	case result := <-p.request:
		p.retireRead()
		p.err = result.err
		if p.err == nil {
			p.current[p.tab] = &result.value
		}
	default:
	}
}

func readMarketInstruments(ctx context.Context, reader marketDataReader) ([]marketInstrumentRow, error) {
	all, err := reader.ListInstruments(ctx, true)
	if err != nil {
		return nil, err
	}
	owned, err := reader.InstrumentProductOwnership(ctx)
	if err != nil {
		return nil, err
	}
	rows := make([]marketInstrumentRow, 0, len(all))
	for _, instrument := range all {
		if owned[instrument.ID.String()] != "" {
			continue
		}
		quote, err := reader.CurrentInstrumentQuote(ctx, instrument.ID)
		if err != nil {
			return nil, err
		}
		rows = append(rows, marketInstrumentRow{instrument: instrument, quote: quote})
	}
	order := domain.AllInstrumentTypes()
	slices.SortStableFunc(rows, func(a, b marketInstrumentRow) int {
		left, right := a.instrument, b.instrument
		leftType, rightType := slices.Index(order, left.Type), slices.Index(order, right.Type)
		if group := cmp.Compare(leftType, rightType); group != 0 {
			return group
		}
		if currency := cmp.Compare(left.QuoteCurrency, right.QuoteCurrency); currency != 0 {
			return currency
		}
		return cmp.Compare(strings.ToLower(left.DisplayLabel()), strings.ToLower(right.DisplayLabel()))
	})
	return rows, nil
}

func readMarketFX(ctx context.Context, reader marketDataReader) ([]marketFXRow, error) {
	preferences, err := reader.ListFXPreferences(ctx)
	if err != nil {
		return nil, err
	}
	overview, err := reader.Overview(ctx, domain.AccountFilter{})
	if err != nil {
		return nil, err
	}
	sources := make(map[marketFXPair]domain.QuoteSourceKind, len(preferences))
	for _, preference := range preferences {
		sources[marketFXPair{preference.CurrencyA, preference.CurrencyB}] = preference.SourceKind
	}
	for _, missing := range overview.MissingInputs {
		if missing.Kind != domain.MissingFXRate {
			continue
		}
		first, second, err := domain.NormalizeFXPair(missing.BaseCurrency, missing.QuoteCurrency)
		if err != nil {
			continue
		}
		pair := marketFXPair{first, second}
		if _, exists := sources[pair]; !exists {
			sources[pair] = ""
		}
	}
	pairs := slices.SortedFunc(maps.Keys(sources), func(a, b marketFXPair) int {
		if first := cmp.Compare(a.first, b.first); first != 0 {
			return first
		}
		return cmp.Compare(a.second, b.second)
	})
	rows := make([]marketFXRow, 0, len(pairs))
	for _, pair := range pairs {
		row := marketFXRow{pair: pair, source: sources[pair]}
		if row.source != "" {
			row.quote, err = reader.CurrentFXQuote(ctx, pair.first, pair.second)
			if err != nil {
				return nil, err
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func marketInstrumentMatches(i domain.Instrument, query string) bool {
	fields := []string{i.Name, i.ShortName, i.QuoteCurrency.String()}
	for _, field := range []*string{i.Symbol, i.ISIN, i.MarketCode, i.ProviderSymbol} {
		if field != nil {
			fields = append(fields, *field)
		}
	}
	return strings.Contains(strings.ToLower(strings.Join(fields, " ")), query)
}
