package application

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/waltwang/nestworth-go/internal/domain"
)

// ValuationService is the sole authoritative reader for current native/base
// values. It consumes persisted observations from one PortfolioSnapshot and
// never performs network I/O.
type ValuationService struct {
	readContext          context.Context
	repository           Repository
	now                  func() time.Time
	fxProviderKey        func() string
	quoteCacheTTL        func() time.Duration
	historical           bool
	historicalMarketDate string
	// A bounded series resolves each instrument once from its complete fact
	// index. Keep that selection's coverage decision when valuing reduced
	// account snapshots, which no longer contain all closure evidence.
	historicalInstrumentSelections map[domain.InstrumentID]historicalInstrumentSelection
}

func NewValuationService(repository Repository, clocks ...func() time.Time) *ValuationService {
	now := time.Now
	if len(clocks) > 0 && clocks[0] != nil {
		now = clocks[0]
	}
	return &ValuationService{repository: repository, now: now}
}

// SetFXProviderKey wires the current application-level provider selection
// into valuation without making valuation perform any provider or registry
// work. A nil callback preserves the source-kind-only behavior useful for
// historical and isolated domain callers.
func (v *ValuationService) SetFXProviderKey(providerKey func() string) {
	v.fxProviderKey = providerKey
}

func (v *ValuationService) SetQuoteCacheTTL(ttl func() time.Duration) {
	v.quoteCacheTTL = ttl
}

// SetHistorical selects the immutable historical resolver. Provider realtime
// observations are deliberately excluded; only a validated close/reference
// with a market-date label may satisfy a closed-day valuation.
func (v *ValuationService) SetHistorical(value bool) { v.historical = value }

// SetHistoricalMarketDate selects the market-date label used by the historical
// daily-summary resolver. Activity and position replay still use the household
// cutoff passed to HistoricalReplay; this date only controls market data.
func (v *ValuationService) SetHistoricalMarketDate(value string) {
	v.historicalMarketDate = strings.TrimSpace(value)
}

func (v *ValuationService) quoteTTL() time.Duration {
	if v != nil && v.quoteCacheTTL != nil {
		if ttl := v.quoteCacheTTL(); ttl > 0 {
			return ttl
		}
	}
	return 12 * time.Hour
}

func (v *ValuationService) historicalDate() string {
	if v != nil {
		if marketDate := strings.TrimSpace(v.historicalMarketDate); marketDate != "" {
			return marketDate
		}
	}
	return v.now().UTC().Format("2006-01-02")
}

func (v *ValuationService) ValueAccounts(snapshot domain.PortfolioSnapshot) ([]domain.AccountValuation, []domain.MissingInputView, error) {
	valued, missing, err := v.evaluate(snapshot)
	if err != nil {
		return nil, nil, err
	}
	accounts := make([]domain.AccountValuation, 0, len(valued))
	for _, item := range valued {
		accounts = append(accounts, item.model)
	}
	return accounts, missing, nil
}

func (v *ValuationService) Account(ctx context.Context, id domain.AccountID) (domain.AccountValuation, error) {
	snapshot, err := v.repository.ReadPortfolioSnapshot(ctx, domain.AccountFilter{IncludeArchived: true})
	if err != nil {
		return domain.AccountValuation{}, err
	}
	valued, _, err := v.evaluate(snapshot)
	if err != nil {
		return domain.AccountValuation{}, err
	}
	for _, item := range valued {
		if item.model.Account.ID == id {
			composition, err := projectAccountComposition(item.model, compositionInstruments(snapshot), snapshot.Household.BaseCurrency)
			if err != nil {
				return domain.AccountValuation{}, err
			}
			item.model.Composition = &composition
			display, err := v.projectAccountDisplayValue(snapshot, item.model)
			if err != nil {
				return domain.AccountValuation{}, err
			}
			item.model.DisplayValue = &display
			return item.model, nil
		}
	}
	return domain.AccountValuation{}, &domain.Error{Code: domain.ErrNotFound, Message: "account was not found"}
}

func (v *ValuationService) Portfolio(ctx context.Context, filter domain.AccountFilter) (domain.PortfolioValuation, error) {
	snapshot, err := v.repository.ReadPortfolioSnapshot(ctx, filter)
	if err != nil {
		return domain.PortfolioValuation{}, err
	}
	return v.PortfolioSnapshot(snapshot)
}

func (v *ValuationService) PortfolioSnapshot(snapshot domain.PortfolioSnapshot) (domain.PortfolioValuation, error) {
	if snapshot.Household == nil {
		return domain.PortfolioValuation{}, nil
	}
	valued, _, err := v.evaluate(snapshot)
	if err != nil {
		return domain.PortfolioValuation{}, err
	}
	portfolio := domain.PortfolioValuation{Currency: snapshot.Household.BaseCurrency, Complete: true}
	valuesByCurrency := map[string]decimal.Decimal{}
	valuesByCountry := map[string]decimal.Decimal{}
	valuesByType := map[string]decimal.Decimal{}
	labelsByCurrency := map[string]string{}
	labelsByCountry := map[string]string{}
	labelsByType := map[string]string{}
	total := decimal.Zero
	hasValue := false
	for _, item := range valued {
		account := item.model.Account
		if account.IsLiability() || account.ArchivedAt != nil {
			continue
		}
		holdingComponents := make([]domain.ValuationComponent, 0, len(item.model.Components))
		holdingTotal := decimal.Zero
		hasHoldingValue := false
		complete := true
		for _, component := range item.model.Components {
			if component.InstrumentID == nil {
				continue
			}
			holdingComponents = append(holdingComponents, component)
			if !component.Available {
				complete = false
			}
			if component.BaseAmount == nil || component.BaseAmountExact == "" {
				continue
			}
			baseAmount, parseErr := decimal.NewFromString(component.BaseAmountExact)
			if parseErr != nil {
				return domain.PortfolioValuation{}, &domain.Error{Code: domain.ErrIntegrity, Field: "amount", Message: "stored valuation amount is invalid"}
			}
			holdingTotal = holdingTotal.Add(baseAmount)
			hasHoldingValue = true
			currencyKey := component.NativeCurrency.String()
			valuesByCurrency[currencyKey] = valuesByCurrency[currencyKey].Add(baseAmount)
			labelsByCurrency[currencyKey] = currencyKey
			countryKey, countryLabel := "unknown", "Unknown"
			typeKey, typeLabel := "manual", "Manual"
			var instrument *domain.Instrument
			if found, ok := instrumentByID(snapshot.Instruments, *component.InstrumentID); ok {
				copied := found
				instrument = &copied
				if instrument.CountryCode != nil {
					countryKey, countryLabel = *instrument.CountryCode, *instrument.CountryCode
				}
			}
			class, classErr := domain.ClassifyAccountComponent(account, instrument, false)
			if classErr != nil {
				return domain.PortfolioValuation{}, classErr
			}
			if class.MissingInstrument {
				portfolio.Complete = false
				continue
			}
			if class.Bucket != "" {
				typeKey, typeLabel = class.Bucket, class.Bucket
			}
			valuesByCountry[countryKey] = valuesByCountry[countryKey].Add(baseAmount)
			labelsByCountry[countryKey] = countryLabel
			valuesByType[typeKey] = valuesByType[typeKey].Add(baseAmount)
			labelsByType[typeKey] = typeLabel
		}
		if len(holdingComponents) == 0 {
			continue
		}
		model := item.model
		model.Components = holdingComponents
		model.Complete = complete
		model.MissingInputs = missingForInstrumentComponents(item.model.MissingInputs, holdingComponents)
		if hasHoldingValue {
			view, err := moneyView(holdingTotal, snapshot.Household.BaseCurrency)
			if err != nil {
				return domain.PortfolioValuation{}, err
			}
			model.BaseValue = &view
		} else {
			model.BaseValue = nil
		}
		portfolio.Accounts = append(portfolio.Accounts, model)
		if !model.Complete {
			portfolio.Complete = false
		}
		if hasHoldingValue {
			total = total.Add(holdingTotal)
			hasValue = true
		}
	}
	portfolio.DisplayValuation, err = currentPortfolioDisplay(portfolio.Accounts, snapshot, v.now())
	if err != nil {
		return domain.PortfolioValuation{}, err
	}
	portfolio.MissingInputs = missingForAccounts(portfolio.Accounts)
	if hasValue {
		view, err := moneyView(total, snapshot.Household.BaseCurrency)
		if err != nil {
			return domain.PortfolioValuation{}, err
		}
		portfolio.ValuedSubtotal = &view
	} else if len(portfolio.MissingInputs) == 0 {
		view, err := moneyView(decimal.Zero, snapshot.Household.BaseCurrency)
		if err != nil {
			return domain.PortfolioValuation{}, err
		}
		portfolio.ValuedSubtotal = &view
	}
	denominator := total
	portfolio.ByCurrency, err = makeAllocations(valuesByCurrency, labelsByCurrency, denominator, snapshot.Household.BaseCurrency)
	if err != nil {
		return domain.PortfolioValuation{}, err
	}
	portfolio.ByCountry, err = makeAllocations(valuesByCountry, labelsByCountry, denominator, snapshot.Household.BaseCurrency)
	if err != nil {
		return domain.PortfolioValuation{}, err
	}
	portfolio.ByInstrumentType, err = makeAllocations(valuesByType, labelsByType, denominator, snapshot.Household.BaseCurrency)
	if err != nil {
		return domain.PortfolioValuation{}, err
	}
	sortAccountValuations(portfolio.Accounts)
	return portfolio, nil
}

func sortAccountValuations(accounts []domain.AccountValuation) {
	sort.SliceStable(accounts, func(i, j int) bool {
		left := accountBaseAmount(accounts[i])
		right := accountBaseAmount(accounts[j])
		if !left.Equal(right) {
			return left.GreaterThan(right)
		}
		return accounts[i].Account.Name < accounts[j].Account.Name
	})
}

func accountBaseAmount(account domain.AccountValuation) decimal.Decimal {
	if account.BaseValue == nil || account.BaseValue.Amount == "" {
		return decimal.Zero
	}
	value, err := decimal.NewFromString(account.BaseValue.Amount)
	if err != nil {
		return decimal.Zero
	}
	return value
}

type valuedAccount struct {
	// Aligned with model.Components before account-level missing-input deduplication.
	componentMissing [][]domain.MissingInputView
	model            domain.AccountValuation
	baseExact        decimal.Decimal
	hasBase          bool
}

func (v *ValuationService) evaluate(snapshot domain.PortfolioSnapshot) ([]valuedAccount, []domain.MissingInputView, error) {
	if snapshot.Household == nil {
		return nil, nil, nil
	}
	instruments := make(map[domain.InstrumentID]domain.Instrument, len(snapshot.Instruments))
	for _, instrument := range snapshot.Instruments {
		instruments[instrument.ID] = instrument
	}
	holdingsByAccount := make(map[domain.AccountID][]domain.Holding)
	for _, holding := range snapshot.Holdings {
		if holding.ArchivedAt == nil {
			holdingsByAccount[holding.AccountID] = append(holdingsByAccount[holding.AccountID], holding)
		}
	}
	cashByAccount := make(map[domain.AccountID][]domain.AccountCashValue)
	for _, cash := range snapshot.CashValues {
		cashByAccount[cash.AccountID] = append(cashByAccount[cash.AccountID], cash)
	}
	valued := make([]valuedAccount, 0, len(snapshot.Accounts))
	allMissing := make([]domain.MissingInputView, 0)
	for _, record := range snapshot.Accounts {
		if err := v.contextErr(); err != nil {
			return nil, nil, err
		}
		if record.Account.ArchivedAt != nil {
			continue
		}
		item, err := v.valueAccount(snapshot, record, instruments, holdingsByAccount[record.Account.ID], cashByAccount[record.Account.ID])
		if err != nil {
			return nil, nil, err
		}
		valued = append(valued, item)
		allMissing = append(allMissing, item.model.MissingInputs...)
	}
	sortMissing(allMissing)
	return valued, deduplicateMissing(allMissing), nil
}

func (v *ValuationService) valueAccount(snapshot domain.PortfolioSnapshot, record domain.AccountRecord, instruments map[domain.InstrumentID]domain.Instrument, holdings []domain.Holding, cash []domain.AccountCashValue) (valuedAccount, error) {
	model := domain.AccountValuation{Account: record.Account, Ownership: record.Ownership, InstitutionName: record.InstitutionName, GroupName: record.GroupName, Complete: true}
	var componentMissing [][]domain.MissingInputView
	baseTotal := decimal.Zero
	hasBase := false
	add := func(component domain.ValuationComponent, missing []domain.MissingInputView) {
		component.MissingInputs = append([]domain.MissingInputView{}, missing...)
		component.StateObservationID = record.StateObservationID
		model.Components = append(model.Components, component)
		componentMissing = append(componentMissing, missing)
		model.MissingInputs = append(model.MissingInputs, missing...)
		if !component.Available || len(missing) > 0 {
			model.Complete = false
		}
		if component.BaseAmountExact != "" {
			if value, err := decimal.NewFromString(component.BaseAmountExact); err == nil {
				baseTotal = baseTotal.Add(value)
				hasBase = true
			}
		}
	}
	if record.Account.TrackingMode == domain.TrackingHoldings {
		sort.Slice(holdings, func(i, j int) bool {
			if holdings[i].SortOrder != holdings[j].SortOrder {
				return holdings[i].SortOrder < holdings[j].SortOrder
			}
			return holdings[i].ID.String() < holdings[j].ID.String()
		})
		for _, holding := range holdings {
			if err := v.contextErr(); err != nil {
				return valuedAccount{}, err
			}
			if holding.ArchivedAt != nil {
				continue
			}
			instrument, ok := instruments[holding.InstrumentID]
			// Archiving an Instrument stops new holdings and quote writes, but
			// does not erase an active retained Holding from valuation/history.
			if !ok {
				missing := domain.MissingInputView{Kind: domain.MissingInstrument, AccountID: record.Account.ID, InstrumentID: &holding.InstrumentID}
				add(domain.ValuationComponent{AccountID: record.Account.ID, HoldingID: &holding.ID, InstrumentID: &holding.InstrumentID, NativeCurrency: record.Account.DefaultCurrency, Available: false}, []domain.MissingInputView{missing})
				continue
			}
			component, missing, err := v.valueHolding(snapshot, record.Account.ID, holding, instrument)
			if err != nil {
				return valuedAccount{}, err
			}
			add(component, missing)
		}
		for _, value := range latestCashValues(cash) {
			component, missing, err := v.valueCash(snapshot, record.Account.ID, value)
			if err != nil {
				return valuedAccount{}, err
			}
			add(component, missing)
		}
	} else if record.LatestValue == nil {
		missing := domain.MissingInputView{Kind: domain.MissingAccountValue, AccountID: record.Account.ID, QuoteCurrency: record.Account.DefaultCurrency}
		add(domain.ValuationComponent{AccountID: record.Account.ID, NativeCurrency: record.Account.DefaultCurrency, Available: false}, []domain.MissingInputView{missing})
	} else {
		component, missing, err := v.valueNative(snapshot, record.Account.ID, nil, record.LatestValue.Amount.Amount(), record.LatestValue.Amount.Currency(), nil)
		if err != nil {
			return valuedAccount{}, err
		}
		component.StateObservationID = record.StateObservationID
		add(component, missing)
	}
	sortMissing(model.MissingInputs)
	model.MissingInputs = deduplicateMissing(model.MissingInputs)
	if hasBase {
		view, err := moneyView(baseTotal, snapshot.Household.BaseCurrency)
		if err != nil {
			return valuedAccount{}, err
		}
		model.BaseValue = &view
	} else if model.Complete {
		view, err := moneyView(decimal.Zero, snapshot.Household.BaseCurrency)
		if err != nil {
			return valuedAccount{}, err
		}
		model.BaseValue = &view
	}
	return valuedAccount{model: model, baseExact: baseTotal, hasBase: hasBase, componentMissing: componentMissing}, nil
}

func (v *ValuationService) valueHolding(snapshot domain.PortfolioSnapshot, accountID domain.AccountID, holding domain.Holding, instrument domain.Instrument) (domain.ValuationComponent, []domain.MissingInputView, error) {
	id := instrument.ID
	name, symbol := instrumentIdentity(instrument)
	if holding.Quantity.IsZero() {
		baseView, err := moneyView(decimal.Zero, snapshot.Household.BaseCurrency)
		if err != nil {
			return domain.ValuationComponent{}, nil, err
		}
		return domain.ValuationComponent{
			AccountID: accountID, HoldingID: &holding.ID, InstrumentID: &id, InstrumentName: name, InstrumentShortName: instrument.ShortName, InstrumentSymbol: symbol,
			NativeAmount: "0", NativeCurrency: instrument.QuoteCurrency, BaseAmount: &baseView,
			PreferenceObservationID: instrument.PreferenceObservationID,
			BaseAmountExact:         "0", Available: true,
		}, nil, nil
	}
	var quote *domain.InstrumentQuote
	historyCoverageComplete := true
	if v.historical {
		selection := v.historicalInstrumentSelections[instrument.ID]
		if v.historicalInstrumentSelections == nil {
			coverage := append([]domain.InstrumentHistoryCoverage{}, snapshot.InstrumentHistoryCoverage...)
			for _, c := range snapshot.InstrumentClosures {
				coverage = append(coverage, domain.InstrumentHistoryCoverage{InstrumentID: c.InstrumentID, ClosedDates: []string{c.Date}})
			}
			selection = selectHistoricalInstrumentQuoteWithCoverageAtMarketDate(instrument, snapshot.InstrumentQuotes, coverage, v.historicalDate(), v.now())
		}
		quote = selection.quote
		historyCoverageComplete = selection.coverageComplete
	} else {
		quote = selectInstrumentQuote(instrument, snapshot.InstrumentQuotes)
	}
	if !v.historical && convertedMetalRequiresFX(instrument, quote) {
		preference := findFXPreference(snapshot.FXPreferences, "USD", instrument.QuoteCurrency)
		if preference == nil {
			preference = &domain.FXPreference{HouseholdID: snapshot.Household.ID, SourceKind: domain.QuoteSourceProvider}
		}
		if selectFXQuote(*preference, snapshot.FXQuotes, "USD", instrument.QuoteCurrency, v.providerKey(), nil) == nil {
			return domain.ValuationComponent{AccountID: accountID, HoldingID: &holding.ID, InstrumentID: &id, InstrumentName: name, InstrumentShortName: instrument.ShortName, InstrumentSymbol: symbol, PreferenceObservationID: instrument.PreferenceObservationID, NativeCurrency: instrument.QuoteCurrency, Available: false}, []domain.MissingInputView{{Kind: domain.MissingFXRate, AccountID: accountID, InstrumentID: &id, InstrumentName: name, InstrumentShortName: instrument.ShortName, InstrumentSymbol: symbol, QuoteSource: preference.SourceKind, BaseCurrency: "USD", QuoteCurrency: instrument.QuoteCurrency}}, nil
		}
	}
	if quote == nil {
		return domain.ValuationComponent{AccountID: accountID, HoldingID: &holding.ID, InstrumentID: &id, InstrumentName: name, InstrumentShortName: instrument.ShortName, InstrumentSymbol: symbol, PreferenceObservationID: instrument.PreferenceObservationID, NativeCurrency: instrument.QuoteCurrency, Available: false}, []domain.MissingInputView{{Kind: domain.MissingInstrumentPrice, AccountID: accountID, InstrumentID: &id, InstrumentName: name, InstrumentShortName: instrument.ShortName, InstrumentSymbol: symbol, QuoteSource: instrument.QuoteSource, QuoteCurrency: instrument.QuoteCurrency}}, nil
	}
	evidence := quoteEvidence(quote.ID.String(), quote.SourceKind, quote.SourceKey, quote.QuotedAt, quote.Delayed, v.now(), v.quoteTTL())
	evidence.EffectiveDate, evidence.ValueEffectiveAt, evidence.FetchedAt = quote.EffectiveDate, quote.ValueEffectiveAt, quote.FetchedAt
	targetDate := v.historicalDate()
	if !v.historical {
		var err error
		targetDate, err = displayDate(snapshot, v.now())
		if err != nil {
			return domain.ValuationComponent{}, nil, err
		}
	}
	// Closed-day freshness requires the same eligible daily anchor as history.
	anchor := selectHistoricalInstrumentQuoteWithCoverageAtMarketDate(instrument, []domain.InstrumentQuote{*quote}, nil, targetDate, v.now()).quote
	evidence.ClosedCarry = instrument.QuoteSource != domain.QuoteSourceManual && quote.SourceKind != domain.QuoteSourceManual && anchor != nil && domain.InstrumentClosedCarry(instrument, quote.EffectiveDate, targetDate, snapshot.InstrumentClosures)
	if evidence.ClosedCarry {
		evidence.Freshness = domain.FreshnessFresh
	}
	evidence.Carried = !evidence.ClosedCarry && instrument.QuoteSource != domain.QuoteSourceManual && quote.SourceKind != domain.QuoteSourceManual && quote.EffectiveDate != "" && quote.EffectiveDate < targetDate
	if instrument.QuoteSource == domain.QuoteSourceManual {
		evidence.Freshness = domain.FreshnessManual
	}
	native, err := holding.Quantity.Multiply(quote.UnitPrice)
	if err != nil {
		var problem *domain.Error
		if !errors.As(err, &problem) || problem.Code != domain.ErrDecimalOverflow {
			return domain.ValuationComponent{}, nil, err
		}
		holdingID := holding.ID
		component := domain.ValuationComponent{
			InstrumentType: instrument.Type, AccountID: accountID, HoldingID: &holdingID, InstrumentID: &id,
			InstrumentName: name, InstrumentShortName: instrument.ShortName, InstrumentSymbol: symbol,
			NativeCurrency: instrument.QuoteCurrency, PriceEvidence: &evidence,
			PreferenceObservationID: instrument.PreferenceObservationID, Available: false,
		}
		missing := []domain.MissingInputView{{Kind: domain.MissingHoldingAmount, AccountID: accountID, InstrumentID: &id,
			InstrumentName: name, InstrumentShortName: instrument.ShortName, InstrumentSymbol: symbol, QuoteCurrency: instrument.QuoteCurrency}}
		if v.historical && !historyCoverageComplete {
			missing = append(missing, domain.MissingInputView{Kind: domain.MissingHistoryCoverage, AccountID: accountID, InstrumentID: &id,
				InstrumentName: name, InstrumentShortName: instrument.ShortName, InstrumentSymbol: symbol, QuoteSource: instrument.QuoteSource, QuoteCurrency: instrument.QuoteCurrency})
		}
		return component, missing, nil
	}
	component, missing, err := v.valueNative(snapshot, accountID, &holding.InstrumentID, native, instrument.QuoteCurrency, &evidence)
	if err != nil {
		return domain.ValuationComponent{}, nil, err
	}
	component.PriceEvidence = &evidence
	component.InstrumentType = instrument.Type
	component.InstrumentName = name
	component.InstrumentShortName = instrument.ShortName
	component.InstrumentSymbol = symbol
	holdingID := holding.ID
	component.HoldingID = &holdingID
	component.PreferenceObservationID = instrument.PreferenceObservationID
	if v.historical && !historyCoverageComplete {
		missing = append(missing, domain.MissingInputView{Kind: domain.MissingHistoryCoverage, AccountID: accountID, InstrumentID: &id, InstrumentName: name, InstrumentShortName: instrument.ShortName, InstrumentSymbol: symbol, QuoteSource: instrument.QuoteSource, QuoteCurrency: instrument.QuoteCurrency})
	}
	return component, missing, nil
}

func instrumentIdentity(instrument domain.Instrument) (string, string) {
	symbol := ""
	if instrument.Symbol != nil {
		symbol = strings.TrimSpace(*instrument.Symbol)
	}
	return strings.TrimSpace(instrument.Name), symbol
}

func (v *ValuationService) valueCash(snapshot domain.PortfolioSnapshot, accountID domain.AccountID, cash domain.AccountCashValue) (domain.ValuationComponent, []domain.MissingInputView, error) {
	return v.valueNative(snapshot, accountID, nil, cash.Amount.Amount(), cash.Amount.Currency(), nil)
}

func (v *ValuationService) valueNative(snapshot domain.PortfolioSnapshot, accountID domain.AccountID, instrumentID *domain.InstrumentID, native decimal.Decimal, currency domain.CurrencyCode, priceEvidence *domain.QuoteEvidenceView) (domain.ValuationComponent, []domain.MissingInputView, error) {
	nativeAmount, err := domain.ParseNativeAmount(native.String())
	if err != nil {
		return domain.ValuationComponent{}, nil, err
	}
	component := domain.ValuationComponent{AccountID: accountID, InstrumentID: cloneInstrumentID(instrumentID), NativeAmount: nativeAmount, NativeCurrency: currency, PriceEvidence: priceEvidence, Available: true}
	if preference := findFXPreference(snapshot.FXPreferences, currency, snapshot.Household.BaseCurrency); preference != nil {
		component.FXPreferenceObservationID = preference.ObservationID
	}
	base, fxEvidence, missing, err := v.convert(snapshot, accountID, native, currency)
	if err != nil {
		return domain.ValuationComponent{}, nil, err
	}
	if missing != nil {
		component.Available = false
		return component, []domain.MissingInputView{*missing}, nil
	}
	component.FXEvidence = fxEvidence
	component.BaseAmountExact = base.String()
	view, err := moneyView(base, snapshot.Household.BaseCurrency)
	if err != nil {
		return domain.ValuationComponent{}, nil, err
	}
	component.BaseAmount = &view
	missingInputs := make([]domain.MissingInputView, 0)
	if v.historical && currency != snapshot.Household.BaseCurrency {
		quote := v.selectFXQuote(snapshot, snapshot.FXQuotes, currency, nil)
		if quote != nil && !historicalFXCoverageCompleteAtMarketDate(snapshot, *quote, v.historicalDate()) {
			missingInputs = append(missingInputs, domain.MissingInputView{Kind: domain.MissingHistoryCoverage, AccountID: accountID, InstrumentID: cloneInstrumentID(instrumentID), QuoteSource: quote.SourceKind, BaseCurrency: snapshot.Household.BaseCurrency, QuoteCurrency: currency})
		}
	}
	return component, missingInputs, nil
}

func (v *ValuationService) convert(snapshot domain.PortfolioSnapshot, accountID domain.AccountID, native decimal.Decimal, currency domain.CurrencyCode) (decimal.Decimal, *domain.QuoteEvidenceView, *domain.MissingInputView, error) {
	return v.convertTo(snapshot, accountID, native, currency, snapshot.Household.BaseCurrency)
}

// convertTo reuses the authoritative pair selector with an explicit target.
// Historical callers retain their original target and resolver semantics.
func (v *ValuationService) convertTo(snapshot domain.PortfolioSnapshot, accountID domain.AccountID, native decimal.Decimal, currency, baseCurrency domain.CurrencyCode) (decimal.Decimal, *domain.QuoteEvidenceView, *domain.MissingInputView, error) {
	if currency == baseCurrency {
		return native, nil, nil, nil
	}
	quote := v.selectFXQuoteTo(snapshot, snapshot.FXQuotes, currency, baseCurrency, nil)
	return v.convertUsingFXQuote(snapshot, accountID, native, currency, baseCurrency, quote)
}

func (v *ValuationService) convertUsingFXQuote(snapshot domain.PortfolioSnapshot, accountID domain.AccountID, amount decimal.Decimal, currency, baseCurrency domain.CurrencyCode, quote *domain.FXQuote) (decimal.Decimal, *domain.QuoteEvidenceView, *domain.MissingInputView, error) {
	if quote == nil {
		return decimal.Zero, nil, &domain.MissingInputView{Kind: domain.MissingFXRate, AccountID: accountID, QuoteSource: implicitFXPreferenceTo(snapshot, currency, baseCurrency).SourceKind, BaseCurrency: baseCurrency, QuoteCurrency: currency}, nil
	}
	converted, err := domain.ConvertFXAmount(amount, currency, baseCurrency, *quote)
	if err != nil {
		return decimal.Zero, nil, nil, err
	}
	evidence, err := v.quoteEvidenceForFXConversion(snapshot, *quote)
	if err != nil {
		return decimal.Zero, nil, nil, err
	}
	return converted, &evidence, nil, nil
}

func (v *ValuationService) quoteEvidenceForFXConversion(snapshot domain.PortfolioSnapshot, quote domain.FXQuote) (domain.QuoteEvidenceView, error) {
	evidence := quoteEvidence(quote.ID.String(), quote.SourceKind, quote.SourceKey, quote.QuotedAt, quote.Delayed, v.now(), v.quoteTTL())
	evidence.EffectiveDate, evidence.ValueEffectiveAt, evidence.FetchedAt = quote.EffectiveDate, quote.ValueEffectiveAt, quote.FetchedAt
	targetDate := v.historicalDate()
	if !v.historical {
		var err error
		targetDate, err = displayDate(snapshot, v.now())
		if err != nil {
			return domain.QuoteEvidenceView{}, err
		}
	}
	preference := implicitFXPreferenceTo(snapshot, quote.BaseCurrency, quote.QuoteCurrency)
	anchor := selectHistoricalFXQuoteAtMarketDate(preference, []domain.FXQuote{quote}, quote.BaseCurrency, quote.QuoteCurrency, v.providerKey(), targetDate, v.now())
	evidence.ClosedCarry = preference.SourceKind != domain.QuoteSourceManual && quote.SourceKind != domain.QuoteSourceManual && anchor != nil && domain.InstrumentClosedCarry(domain.Instrument{Type: domain.InstrumentStock}, quote.EffectiveDate, targetDate, nil)
	if evidence.ClosedCarry {
		evidence.Freshness = domain.FreshnessFresh
	}
	evidence.Carried = !evidence.ClosedCarry && quote.SourceKind != domain.QuoteSourceManual && quote.EffectiveDate != "" && quote.EffectiveDate < targetDate
	return evidence, nil
}

func (v *ValuationService) providerKey() string {
	if v == nil || v.fxProviderKey == nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(v.fxProviderKey()))
}

// selectFXQuote is the single FX observation selector for live valuation,
// historical snapshots, realized gain, acquisition FX, and dividend income.
// An explicit stored preference wins; otherwise the configured/default
// provider key is used. Only persisted quotes are considered.
func (v *ValuationService) selectFXQuote(snapshot domain.PortfolioSnapshot, quotes []domain.FXQuote, native domain.CurrencyCode, cutoff *time.Time) *domain.FXQuote {
	if snapshot.Household == nil {
		return nil
	}
	return v.selectFXQuoteTo(snapshot, quotes, native, snapshot.Household.BaseCurrency, cutoff)
}

func (v *ValuationService) selectFXQuoteTo(snapshot domain.PortfolioSnapshot, quotes []domain.FXQuote, native, target domain.CurrencyCode, cutoff *time.Time) *domain.FXQuote {
	preference := implicitFXPreferenceTo(snapshot, native, target)
	if v.historical {
		marketDate := v.historicalDate()
		when := v.now()
		if cutoff != nil {
			when = *cutoff
		}
		return selectHistoricalFXQuoteAtMarketDate(preference, quotes, native, target, v.providerKey(), marketDate, when)
	}
	return selectFXQuote(preference, quotes, native, target, v.providerKey(), cutoff)
}

func (v *ValuationService) fxRateAtOrBefore(snapshot domain.PortfolioSnapshot, quotes []domain.FXQuote, native domain.CurrencyCode, cutoff time.Time) (decimal.Decimal, bool) {
	if snapshot.Household == nil {
		return decimal.Zero, false
	}
	if native == snapshot.Household.BaseCurrency {
		return decimal.NewFromInt(1), true
	}
	return fxRateFromQuote(v.selectFXQuote(snapshot, quotes, native, &cutoff), native, snapshot.Household.BaseCurrency)
}

func implicitFXPreference(snapshot domain.PortfolioSnapshot, native domain.CurrencyCode) domain.FXPreference {
	return implicitFXPreferenceTo(snapshot, native, snapshot.Household.BaseCurrency)
}

func implicitFXPreferenceTo(snapshot domain.PortfolioSnapshot, native, base domain.CurrencyCode) domain.FXPreference {
	if preference := findFXPreference(snapshot.FXPreferences, native, base); preference != nil {
		return *preference
	}
	return domain.FXPreference{HouseholdID: snapshot.Household.ID, CurrencyA: native, CurrencyB: base, SourceKind: domain.QuoteSourceProvider}
}

func fxRateFromQuote(quote *domain.FXQuote, native, householdBase domain.CurrencyCode) (decimal.Decimal, bool) {
	if quote == nil {
		return decimal.Zero, false
	}
	if quote.BaseCurrency == native && quote.QuoteCurrency == householdBase {
		return quote.Rate.Decimal(), true
	}
	return decimal.NewFromInt(1).Div(quote.Rate.Decimal()), true
}

func selectInstrumentQuote(instrument domain.Instrument, quotes []domain.InstrumentQuote) *domain.InstrumentQuote {
	var selection currentQuoteSelection[*domain.InstrumentQuote]
	for index := range quotes {
		quote := &quotes[index]
		if quote.InstrumentID != instrument.ID || !quoteSourceAllowed(instrument.QuoteSource, quote.SourceKind) || quote.Currency != instrument.QuoteCurrency {
			continue
		}
		selection.add(quote, instrumentQuoteOrder(*quote))
	}
	return selection.selected()
}

// Agent observations can supplement a saved provider or manual preference.
// Selecting Agent as the preference makes it the only eligible source.
func quoteSourceAllowed(preference, source domain.QuoteSourceKind) bool {
	if source == domain.QuoteSourceAgent {
		return true
	}
	return preference == source
}

func currentQuoteLater(source domain.QuoteSourceKind, quotedAt, createdAt time.Time, id string, otherSource domain.QuoteSourceKind, otherQuotedAt, otherCreatedAt time.Time, otherID string) bool {
	if !quotedAt.Equal(otherQuotedAt) {
		return quotedAt.After(otherQuotedAt)
	}
	if source != otherSource && (source == domain.QuoteSourceAgent || otherSource == domain.QuoteSourceAgent) {
		return source == domain.QuoteSourceAgent
	}
	return quoteLater(quotedAt, createdAt, id, otherQuotedAt, otherCreatedAt, otherID)
}

type historicalInstrumentSelection struct {
	quote            *domain.InstrumentQuote
	coverageComplete bool
}

func selectHistoricalInstrumentQuoteWithCoverageAtMarketDate(instrument domain.Instrument, quotes []domain.InstrumentQuote, coverage []domain.InstrumentHistoryCoverage, marketDate string, cutoff time.Time) historicalInstrumentSelection {
	marketDate = strings.TrimSpace(marketDate)
	if marketDate == "" && !cutoff.IsZero() {
		marketDate = cutoff.UTC().Format("2006-01-02")
	}
	var selected *domain.InstrumentQuote
	for index := range quotes {
		quote := &quotes[index]
		if quote.InstrumentID != instrument.ID || quote.Currency != instrument.QuoteCurrency {
			continue
		}
		if !quoteSourceAllowed(instrument.QuoteSource, quote.SourceKind) {
			continue
		}
		if quote.SourceKind == domain.QuoteSourceManual {
			if quote.SourceKind != domain.QuoteSourceManual || (quote.ObservationKind != "" && quote.ObservationKind != string(InstrumentObservationManual)) {
				continue
			}
		} else if quote.SourceKind == domain.QuoteSourceAgent {
			if quote.ObservationKind != string(InstrumentObservationClose) || quote.ValueEffectiveAt.IsZero() || strings.TrimSpace(quote.EffectiveDate) == "" || quote.EffectiveDate > marketDate || !historicalAgentInstrumentQualityMatches(*quote) {
				continue
			}
		} else {
			if quote.SourceKind != domain.QuoteSourceProvider || quote.ObservationKind != string(InstrumentObservationClose) || quote.ValueEffectiveAt.IsZero() {
				continue
			}
			if instrument.ProviderKey == nil || strings.TrimSpace(*instrument.ProviderKey) == "" || strings.ToLower(strings.TrimSpace(quote.SourceKey)) != strings.ToLower(strings.TrimSpace(*instrument.ProviderKey)) {
				continue
			}
			if instrument.ProviderBindingRevision <= 0 || quote.BindingRevision != instrument.ProviderBindingRevision {
				continue
			}
			if !historicalInstrumentQualityMatches(*quote) {
				continue
			}
			if strings.TrimSpace(quote.EffectiveDate) == "" || strings.TrimSpace(quote.EffectiveDate) > marketDate {
				continue
			}
		}
		effective := quote.ValueEffectiveAt
		if effective.IsZero() {
			effective = quote.QuotedAt
		}
		if effective.IsZero() || (quote.SourceKind == domain.QuoteSourceManual && effective.After(cutoff)) {
			continue
		}
		selectedEffective := time.Time{}
		if selected != nil {
			selectedEffective = selected.ValueEffectiveAt
			if selectedEffective.IsZero() {
				selectedEffective = selected.QuotedAt
			}
		}
		if selected == nil || historicalInstrumentQuoteLater(*quote, *selected, marketDate, effective, selectedEffective) {
			selected = quote
		}
	}
	selection := historicalInstrumentSelection{quote: selected, coverageComplete: true}
	if selected != nil && domain.InstrumentClosedCarry(instrument, selected.EffectiveDate, marketDate, closureFactsFromCoverage(instrument.ID, coverage)) {
		return selection
	}
	if selected != nil && instrument.QuoteSource != domain.QuoteSourceManual {
		switch selected.SourceKind {
		case domain.QuoteSourceProvider:
			selection.coverageComplete = historicalInstrumentCoverageCompleteAtMarketDate(instrument, *selected, coverage, marketDate)
		case domain.QuoteSourceAgent:
			selection.coverageComplete = agentInstrumentCarryComplete(*selected, agentInstrumentClosureCoverage(instrument, quotes, coverage), marketDate)
		}
	}
	return selection
}

func agentInstrumentClosureCoverage(instrument domain.Instrument, quotes []domain.InstrumentQuote, coverage []domain.InstrumentHistoryCoverage) domain.InstrumentHistoryCoverage {
	result := domain.InstrumentHistoryCoverage{InstrumentID: instrument.ID, InstrumentType: string(instrument.Type), Market: instrumentMarket(instrument)}
	for _, c := range coverage {
		if c.InstrumentID == instrument.ID {
			result.ClosedDates = append(result.ClosedDates, c.ClosedDates...)
		}
	}
	if instrument.ProviderSymbol != nil {
		result.ProviderSymbol = *instrument.ProviderSymbol
	}
	for _, quote := range quotes {
		if quote.InstrumentID == instrument.ID && quote.SourceKind == domain.QuoteSourceAgent && quote.ObservationKind == string(InstrumentObservationClose) && !quote.ValueEffectiveAt.IsZero() && quote.EffectiveDate != "" && historicalAgentInstrumentQualityMatches(quote) {
			result.CloseMarketDates = append(result.CloseMarketDates, quote.EffectiveDate)
		}
	}
	if instrument.QuoteSource == domain.QuoteSourceProvider && instrument.ProviderKey != nil {
		for _, item := range coverage {
			if item.InstrumentID == instrument.ID && strings.EqualFold(item.ProviderKey, *instrument.ProviderKey) && item.BindingRevision == instrument.ProviderBindingRevision {
				result.CloseMarketDates = append(result.CloseMarketDates, item.CloseMarketDates...)
				result.NoObservationDates = append(result.NoObservationDates, item.NoObservationDates...)
				result.UnverifiedDates = append(result.UnverifiedDates, item.UnverifiedDates...)
			}
		}
	}
	return result
}

func agentInstrumentCarryComplete(selected domain.InstrumentQuote, closure domain.InstrumentHistoryCoverage, marketDate string) bool {
	if selected.EffectiveDate == marketDate {
		return true
	}
	// A preceding NAV is valid across default weekends and explicit closed days;
	// other dates still require their own publication evidence.
	if domain.InstrumentClosedCarry(domain.Instrument{ID: selected.InstrumentID, Type: domain.InstrumentType(closure.InstrumentType)}, selected.EffectiveDate, marketDate, closureFactsFromCoverage(selected.InstrumentID, []domain.InstrumentHistoryCoverage{closure})) {
		return true
	}
	if selected.PriceBasis != "agent_raw_close_v1" {
		return false
	}
	dates, err := domain.InclusiveMarketDates(selected.EffectiveDate, marketDate)
	if err != nil {
		return false
	}
	closes := indexStrings(closure.CloseMarketDates)
	noObservation := indexStrings(closure.NoObservationDates)
	for _, date := range dates {
		label := string(date)
		if label == selected.EffectiveDate {
			continue
		}
		if _, ok := closes[label]; ok {
			continue
		}
		if _, ok := noObservation[label]; ok {
			continue
		}
		if instrumentKnownClosedDate(closure, label) || domain.InferredInstrumentClosure(closure, label) {
			continue
		}
		return false
	}
	return true
}

func historicalAgentInstrumentQualityMatches(quote domain.InstrumentQuote) bool {
	return strings.TrimSpace(quote.SourcePolicyVersion) != "" && strings.TrimSpace(quote.PriceBasis) != "" && strings.TrimSpace(quote.TimestampBasis) != ""
}

func historicalInstrumentQuoteLater(candidate, selected domain.InstrumentQuote, marketDate string, candidateEffective, selectedEffective time.Time) bool {
	if candidate.SourceKind == domain.QuoteSourceAgent && candidate.EffectiveDate == marketDate && (selected.SourceKind != domain.QuoteSourceAgent || selected.EffectiveDate != marketDate) {
		return true
	}
	if selected.SourceKind == domain.QuoteSourceAgent && selected.EffectiveDate == marketDate && (candidate.SourceKind != domain.QuoteSourceAgent || candidate.EffectiveDate != marketDate) {
		return false
	}
	if candidate.SourceKind == domain.QuoteSourceManual || selected.SourceKind == domain.QuoteSourceManual {
		if !candidateEffective.Equal(selectedEffective) {
			return candidateEffective.After(selectedEffective)
		}
	} else if candidate.EffectiveDate != selected.EffectiveDate {
		return candidate.EffectiveDate > selected.EffectiveDate
	}
	if candidate.SourceKind != selected.SourceKind && (candidate.SourceKind == domain.QuoteSourceAgent || selected.SourceKind == domain.QuoteSourceAgent) {
		return candidate.SourceKind == domain.QuoteSourceAgent
	}
	if candidate.SourceKind == domain.QuoteSourceManual {
		return historicalQuoteLater(candidate, selected, candidateEffective, selectedEffective)
	}
	return historicalMarketDateQuoteLater(candidate, selected)
}

func historicalInstrumentCoverageCompleteAtMarketDate(instrument domain.Instrument, quote domain.InstrumentQuote, coverage []domain.InstrumentHistoryCoverage, marketDate string) bool {
	if instrument.ProviderKey == nil || strings.TrimSpace(*instrument.ProviderKey) == "" || instrument.ProviderBindingRevision <= 0 {
		return false
	}
	providerKey := strings.TrimSpace(*instrument.ProviderKey)
	policy := strings.TrimSpace(quote.SourcePolicyVersion)
	startDate := strings.TrimSpace(quote.EffectiveDate)
	marketDate = strings.TrimSpace(marketDate)
	if startDate == "" || marketDate == "" || startDate > marketDate {
		return false
	}
	dates, err := domain.InclusiveMarketDates(startDate, marketDate)
	if err != nil {
		return false
	}
	for _, item := range coverage {
		if item.InstrumentID != instrument.ID || !strings.EqualFold(strings.TrimSpace(item.ProviderKey), providerKey) || item.BindingRevision != instrument.ProviderBindingRevision || strings.TrimSpace(item.SourcePolicyVersion) != policy {
			continue
		}
		closes := make(map[string]struct{}, len(item.CloseMarketDates))
		for _, date := range item.CloseMarketDates {
			closes[date] = struct{}{}
		}
		noObservation := make(map[string]struct{}, len(item.NoObservationDates))
		for _, date := range item.NoObservationDates {
			noObservation[date] = struct{}{}
		}
		unverified := make(map[string]struct{}, len(item.UnverifiedDates))
		for _, date := range item.UnverifiedDates {
			unverified[date] = struct{}{}
		}
		for _, date := range dates {
			if _, verifiedClose := closes[date]; verifiedClose {
				continue
			}
			// A verified exchange closure supersedes a legacy pending fetch.
			if domain.InstrumentExchangeHoliday(domain.InstrumentType(item.InstrumentType), item.Market, date) {
				continue
			}
			if _, pending := unverified[date]; pending {
				return false
			}
			if _, verifiedNoObservation := noObservation[date]; verifiedNoObservation {
				continue
			}
			if instrumentKnownClosedDate(item, date) || domain.InferredInstrumentClosure(item, date) {
				continue
			}
			// Outside the inferred-closure interval, an absent observation
			// still leaves the carried value incomplete.
			return false
		}
		return true
	}
	return false
}

func historicalFXCoverageCompleteAtMarketDate(snapshot domain.PortfolioSnapshot, quote domain.FXQuote, marketDate string) bool {
	if domain.InstrumentClosedCarry(domain.Instrument{Type: domain.InstrumentStock}, quote.EffectiveDate, marketDate, nil) {
		return true
	}
	if quote.SourceKind == domain.QuoteSourceAgent {
		return quote.EffectiveDate == marketDate
	}
	if quote.SourceKind != domain.QuoteSourceProvider || quote.SourcePolicyVersion == "" {
		return quote.SourceKind == domain.QuoteSourceManual
	}
	startDate := strings.TrimSpace(quote.EffectiveDate)
	marketDate = strings.TrimSpace(marketDate)
	if startDate == "" || marketDate == "" || startDate > marketDate {
		return false
	}
	dates, err := domain.InclusiveMarketDates(startDate, marketDate)
	if err != nil {
		return false
	}
	for _, item := range snapshot.FXHistoryCoverage {
		if !strings.EqualFold(strings.TrimSpace(item.ProviderKey), strings.TrimSpace(quote.SourceKey)) || strings.TrimSpace(item.SourcePolicyVersion) != strings.TrimSpace(quote.SourcePolicyVersion) {
			continue
		}
		if !((item.BaseCurrency == quote.BaseCurrency && item.QuoteCurrency == quote.QuoteCurrency) || (item.BaseCurrency == quote.QuoteCurrency && item.QuoteCurrency == quote.BaseCurrency)) {
			continue
		}
		closes := make(map[string]struct{}, len(item.DailyReferenceDates))
		for _, date := range item.DailyReferenceDates {
			closes[date] = struct{}{}
		}
		noObservation := make(map[string]struct{}, len(item.NoObservationDates))
		for _, date := range item.NoObservationDates {
			noObservation[date] = struct{}{}
		}
		unverified := make(map[string]struct{}, len(item.UnverifiedDates))
		for _, date := range item.UnverifiedDates {
			unverified[date] = struct{}{}
		}
		for _, date := range dates {
			if _, ok := closes[date]; ok {
				continue
			}
			if _, pending := unverified[date]; pending {
				return false
			}
			if _, ok := noObservation[date]; ok {
				continue
			}
			return false
		}
		return true
	}
	return false
}

func selectFXQuote(preference domain.FXPreference, quotes []domain.FXQuote, native, householdBase domain.CurrencyCode, providerKey string, cutoff *time.Time) *domain.FXQuote {
	providerKey = strings.ToLower(strings.TrimSpace(providerKey))
	var selection currentQuoteSelection[*domain.FXQuote]
	for index := range quotes {
		quote := &quotes[index]
		if quote.HouseholdID != preference.HouseholdID || !quoteSourceAllowed(preference.SourceKind, quote.SourceKind) {
			continue
		}
		if cutoff != nil && quote.QuotedAt.After(*cutoff) {
			continue
		}
		if quote.SourceKind == domain.QuoteSourceProvider && providerKey != "" && strings.ToLower(strings.TrimSpace(quote.SourceKey)) != providerKey {
			continue
		}
		if !((quote.BaseCurrency == native && quote.QuoteCurrency == householdBase) || (quote.BaseCurrency == householdBase && quote.QuoteCurrency == native)) {
			continue
		}
		selection.add(quote, fxQuoteOrder(*quote))
	}
	return selection.selected()
}

func selectHistoricalFXQuoteAtMarketDate(preference domain.FXPreference, quotes []domain.FXQuote, native, householdBase domain.CurrencyCode, providerKey, marketDate string, cutoff time.Time) *domain.FXQuote {
	providerKey = strings.ToLower(strings.TrimSpace(providerKey))
	marketDate = strings.TrimSpace(marketDate)
	if marketDate == "" && !cutoff.IsZero() {
		marketDate = cutoff.UTC().Format("2006-01-02")
	}
	var selected *domain.FXQuote
	for index := range quotes {
		quote := &quotes[index]
		if quote.HouseholdID != preference.HouseholdID || !((quote.BaseCurrency == native && quote.QuoteCurrency == householdBase) || (quote.BaseCurrency == householdBase && quote.QuoteCurrency == native)) {
			continue
		}
		if !quoteSourceAllowed(preference.SourceKind, quote.SourceKind) {
			continue
		}
		if quote.SourceKind == domain.QuoteSourceManual {
			if quote.SourceKind != domain.QuoteSourceManual || (quote.ObservationKind != "" && quote.ObservationKind != string(FXObservationManual)) {
				continue
			}
		} else if quote.SourceKind == domain.QuoteSourceAgent {
			if quote.ObservationKind != string(FXObservationDailyReference) || strings.TrimSpace(quote.EffectiveDate) == "" || quote.EffectiveDate > marketDate || quote.ValueEffectiveAt.IsZero() || strings.TrimSpace(quote.SourcePolicyVersion) == "" || strings.TrimSpace(quote.TimestampBasis) == "" {
				continue
			}
		} else {
			if quote.SourceKind != domain.QuoteSourceProvider || quote.ObservationKind != string(FXObservationDailyReference) || strings.TrimSpace(quote.SourcePolicyVersion) == "" {
				continue
			}
			if providerKey != "" && strings.ToLower(strings.TrimSpace(quote.SourceKey)) != providerKey {
				continue
			}
			if !historicalFXQualityMatches(*quote, providerKey) {
				continue
			}
			if strings.TrimSpace(quote.EffectiveDate) == "" || strings.TrimSpace(quote.EffectiveDate) > marketDate {
				continue
			}
		}
		effective := quote.ValueEffectiveAt
		if effective.IsZero() {
			effective = quote.QuotedAt
		}
		if effective.IsZero() || (quote.SourceKind == domain.QuoteSourceManual && effective.After(cutoff)) {
			continue
		}
		selectedEffective := time.Time{}
		if selected != nil {
			selectedEffective = selected.ValueEffectiveAt
			if selectedEffective.IsZero() {
				selectedEffective = selected.QuotedAt
			}
		}
		if selected == nil || historicalFXQuoteLaterWithAgent(*quote, *selected, marketDate, effective, selectedEffective) {
			selected = quote
		}
	}
	return selected
}

func historicalFXQuoteLaterWithAgent(candidate, selected domain.FXQuote, marketDate string, candidateEffective, selectedEffective time.Time) bool {
	if candidate.SourceKind == domain.QuoteSourceAgent && candidate.EffectiveDate == marketDate && (selected.SourceKind != domain.QuoteSourceAgent || selected.EffectiveDate != marketDate) {
		return true
	}
	if selected.SourceKind == domain.QuoteSourceAgent && selected.EffectiveDate == marketDate && (candidate.SourceKind != domain.QuoteSourceAgent || candidate.EffectiveDate != marketDate) {
		return false
	}
	if candidate.SourceKind == domain.QuoteSourceManual || selected.SourceKind == domain.QuoteSourceManual {
		if !candidateEffective.Equal(selectedEffective) {
			return candidateEffective.After(selectedEffective)
		}
	} else if candidate.EffectiveDate != selected.EffectiveDate {
		return candidate.EffectiveDate > selected.EffectiveDate
	}
	if candidate.SourceKind != selected.SourceKind && (candidate.SourceKind == domain.QuoteSourceAgent || selected.SourceKind == domain.QuoteSourceAgent) {
		return candidate.SourceKind == domain.QuoteSourceAgent
	}
	if candidate.SourceKind == domain.QuoteSourceManual {
		return historicalFXQuoteLater(candidate, selected, candidateEffective, selectedEffective)
	}
	return historicalMarketDateFXQuoteLater(candidate, selected)
}

func historicalInstrumentQualityMatches(quote domain.InstrumentQuote) bool {
	priceBasis := strings.TrimSpace(quote.PriceBasis)
	policy := strings.TrimSpace(quote.SourcePolicyVersion)
	timestampBasis := strings.TrimSpace(quote.TimestampBasis)
	if priceBasis == "" || policy == "" || timestampBasis == "" || priceBasis == string(PriceBasisUnsupported) || priceBasis == string(PriceBasisYahooCloseUnverified) {
		return false
	}
	if archived, valid := domain.ArchivedInstrumentQuality(strings.ToLower(strings.TrimSpace(quote.SourceKey)), priceBasis, policy, timestampBasis); archived {
		return valid
	}
	switch strings.ToLower(strings.TrimSpace(quote.SourceKey)) {
	case domain.CoinGeckoProviderKey:
		return timestampBasis == string(TimestampBasisObservedPublication) && priceBasis == domain.CoinGeckoDailyPriceBasis && policy == domain.CoinGeckoDailyPriceBasis
	case domain.YahooFinanceProviderKey:
		if priceBasis != string(PriceBasisYahooClose) || policy != string(PriceBasisYahooClose) {
			return false
		}
		switch timestampBasis {
		case string(TimestampBasisSessionClose), string(TimestampBasisPolicyDerived):
			return true
		default:
			return false
		}
	default:
		return timestampBasis == string(TimestampBasisSessionClose)
	}
}

func historicalFXQualityMatches(quote domain.FXQuote, providerKey string) bool {
	timestampBasis := strings.TrimSpace(quote.TimestampBasis)
	policy := strings.TrimSpace(quote.SourcePolicyVersion)
	if timestampBasis == "" || policy == "" {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(providerKey), domain.FrankfurterProviderKey) || strings.EqualFold(strings.TrimSpace(quote.SourceKey), domain.FrankfurterProviderKey) {
		return timestampBasis == string(TimestampBasisPolicyDerived) && policy == domain.FrankfurterV2BlendedPolicy
	}
	return true
}

func historicalQuoteLater(candidate, selected domain.InstrumentQuote, candidateEffective, selectedEffective time.Time) bool {
	if !candidateEffective.Equal(selectedEffective) {
		return candidateEffective.After(selectedEffective)
	}
	if !candidate.CreatedAt.Equal(selected.CreatedAt) {
		return candidate.CreatedAt.After(selected.CreatedAt)
	}
	if candidate.Revision != selected.Revision {
		return candidate.Revision > selected.Revision
	}
	return candidate.ID.String() > selected.ID.String()
}

func historicalMarketDateQuoteLater(candidate, selected domain.InstrumentQuote) bool {
	if candidate.EffectiveDate != selected.EffectiveDate {
		return candidate.EffectiveDate > selected.EffectiveDate
	}
	if candidate.Revision != selected.Revision {
		return candidate.Revision > selected.Revision
	}
	if !candidate.CreatedAt.Equal(selected.CreatedAt) {
		return candidate.CreatedAt.After(selected.CreatedAt)
	}
	return candidate.ID.String() > selected.ID.String()
}

func historicalFXQuoteLater(candidate, selected domain.FXQuote, candidateEffective, selectedEffective time.Time) bool {
	if !candidateEffective.Equal(selectedEffective) {
		return candidateEffective.After(selectedEffective)
	}
	if !candidate.CreatedAt.Equal(selected.CreatedAt) {
		return candidate.CreatedAt.After(selected.CreatedAt)
	}
	if candidate.Revision != selected.Revision {
		return candidate.Revision > selected.Revision
	}
	return candidate.ID.String() > selected.ID.String()
}

func historicalMarketDateFXQuoteLater(candidate, selected domain.FXQuote) bool {
	if candidate.EffectiveDate != selected.EffectiveDate {
		return candidate.EffectiveDate > selected.EffectiveDate
	}
	if candidate.Revision != selected.Revision {
		return candidate.Revision > selected.Revision
	}
	if !candidate.CreatedAt.Equal(selected.CreatedAt) {
		return candidate.CreatedAt.After(selected.CreatedAt)
	}
	return candidate.ID.String() > selected.ID.String()
}

func findFXPreference(preferences []domain.FXPreference, first, second domain.CurrencyCode) *domain.FXPreference {
	a, b, err := domain.NormalizeFXPair(first, second)
	if err != nil {
		return nil
	}
	for index := range preferences {
		if preferences[index].CurrencyA == a && preferences[index].CurrencyB == b {
			return &preferences[index]
		}
	}
	return nil
}

func quoteLater(quotedAt, createdAt time.Time, id string, otherQuotedAt, otherCreatedAt time.Time, otherID string) bool {
	if !quotedAt.Equal(otherQuotedAt) {
		return quotedAt.After(otherQuotedAt)
	}
	if !createdAt.Equal(otherCreatedAt) {
		return createdAt.After(otherCreatedAt)
	}
	return id > otherID
}

func quoteEvidence(id string, source domain.QuoteSourceKind, key string, quotedAt time.Time, delayed bool, now time.Time, ttl time.Duration) domain.QuoteEvidenceView {
	return domain.QuoteEvidenceView{ObservationID: id, Source: source, SourceKey: key, QuotedAt: quotedAt, Freshness: domain.QuoteFreshness(source, delayed, quotedAt, now, ttl), Delayed: delayed}
}

func latestCashValues(values []domain.AccountCashValue) []domain.AccountCashValue {
	latest := map[domain.CurrencyCode]domain.AccountCashValue{}
	for _, value := range values {
		current, ok := latest[value.Amount.Currency()]
		if !ok || quoteLater(value.EffectiveAt, value.CreatedAt, value.ID.String(), current.EffectiveAt, current.CreatedAt, current.ID.String()) {
			latest[value.Amount.Currency()] = value
		}
	}
	result := make([]domain.AccountCashValue, 0, len(latest))
	for _, value := range latest {
		result = append(result, value)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Amount.Currency() != result[j].Amount.Currency() {
			return result[i].Amount.Currency() < result[j].Amount.Currency()
		}
		return result[i].ID.String() < result[j].ID.String()
	})
	return result
}

func moneyView(value decimal.Decimal, currency domain.CurrencyCode) (domain.MoneyView, error) {
	money, err := domain.NewMoney(value, currency)
	if err != nil {
		return domain.MoneyView{}, err
	}
	return domain.MoneyView{Amount: money.CanonicalAmount(), Currency: money.Currency()}, nil
}

func makeAllocations(values map[string]decimal.Decimal, labels map[string]string, denominator decimal.Decimal, currency domain.CurrencyCode) ([]domain.AllocationView, error) {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	shares := make(map[string]int, len(keys))
	type remainder struct {
		key   string
		value decimal.Decimal
	}
	remainders := make([]remainder, 0, len(keys))
	allocated := 0
	if !denominator.IsZero() {
		for _, key := range keys {
			exact := values[key].Mul(decimal.NewFromInt(domain.TotalOwnershipBPS)).Div(denominator)
			floor := int(exact.IntPart())
			shares[key] = floor
			allocated += floor
			remainders = append(remainders, remainder{key: key, value: exact.Sub(decimal.NewFromInt(int64(floor)))})
		}
	}
	remaining := domain.TotalOwnershipBPS - allocated
	sort.SliceStable(remainders, func(i, j int) bool {
		if remainders[i].value.Equal(remainders[j].value) {
			return remainders[i].key < remainders[j].key
		}
		return remainders[i].value.GreaterThan(remainders[j].value)
	})
	for index := 0; index < remaining && index < len(remainders); index++ {
		shares[remainders[index].key]++
	}
	result := make([]domain.AllocationView, 0, len(keys))
	for _, key := range keys {
		amount, err := moneyView(values[key], currency)
		if err != nil {
			return nil, err
		}
		label := labels[key]
		if label == "" {
			label = key
		}
		result = append(result, domain.AllocationView{Key: key, Label: label, Amount: amount, ShareBPS: shares[key]})
	}
	sort.SliceStable(result, func(i, j int) bool {
		left, leftErr := decimal.NewFromString(result[i].Amount.Amount)
		right, rightErr := decimal.NewFromString(result[j].Amount.Amount)
		if leftErr != nil || rightErr != nil || left.Equal(right) {
			return result[i].Key < result[j].Key
		}
		return left.GreaterThan(right)
	})
	return result, nil
}

func missingForInstrumentComponents(missing []domain.MissingInputView, holdings []domain.ValuationComponent) []domain.MissingInputView {
	currencies := make(map[domain.CurrencyCode]struct{}, len(holdings))
	instruments := make(map[domain.InstrumentID]struct{}, len(holdings))
	for _, component := range holdings {
		currencies[component.NativeCurrency] = struct{}{}
		if component.InstrumentID != nil {
			instruments[*component.InstrumentID] = struct{}{}
		}
	}
	filtered := make([]domain.MissingInputView, 0, len(missing))
	for _, item := range missing {
		switch item.Kind {
		case domain.MissingAccountValue:
			continue
		case domain.MissingInstrumentPrice, domain.MissingInstrument, domain.MissingHoldingAmount:
			if item.InstrumentID != nil {
				if _, ok := instruments[*item.InstrumentID]; ok {
					filtered = append(filtered, item)
				}
			}
		case domain.MissingFXRate:
			if _, ok := currencies[item.QuoteCurrency]; ok {
				filtered = append(filtered, item)
			}
		default:
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func missingForAccounts(accounts []domain.AccountValuation) []domain.MissingInputView {
	missing := make([]domain.MissingInputView, 0)
	for _, account := range accounts {
		missing = append(missing, account.MissingInputs...)
	}
	sortMissing(missing)
	return deduplicateMissing(missing)
}

func sortMissing(missing []domain.MissingInputView) {
	sort.Slice(missing, func(i, j int) bool {
		left, right := missing[i], missing[j]
		if left.Kind != right.Kind {
			return left.Kind < right.Kind
		}
		if left.AccountID != right.AccountID {
			return left.AccountID < right.AccountID
		}
		leftInstrument, rightInstrument := "", ""
		if left.InstrumentID != nil {
			leftInstrument = left.InstrumentID.String()
		}
		if right.InstrumentID != nil {
			rightInstrument = right.InstrumentID.String()
		}
		if leftInstrument != rightInstrument {
			return leftInstrument < rightInstrument
		}
		if left.BaseCurrency != right.BaseCurrency {
			return left.BaseCurrency < right.BaseCurrency
		}
		return left.QuoteCurrency < right.QuoteCurrency
	})
}

func deduplicateMissing(missing []domain.MissingInputView) []domain.MissingInputView {
	result := make([]domain.MissingInputView, 0, len(missing))
	seen := map[string]struct{}{}
	for _, item := range missing {
		instrumentID := ""
		if item.InstrumentID != nil {
			instrumentID = item.InstrumentID.String()
		}
		key := strings.Join([]string{string(item.Kind), item.AccountID.String(), instrumentID, item.BaseCurrency.String(), item.QuoteCurrency.String()}, "|")
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

func instrumentByID(instruments []domain.Instrument, id domain.InstrumentID) (domain.Instrument, bool) {
	for _, instrument := range instruments {
		if instrument.ID == id {
			return instrument, true
		}
	}
	return domain.Instrument{}, false
}

func cloneInstrumentID(id *domain.InstrumentID) *domain.InstrumentID {
	if id == nil {
		return nil
	}
	copy := *id
	return &copy
}

func exactBaseAmount(account domain.AccountValuation) (decimal.Decimal, error) {
	total := decimal.Zero
	for _, component := range account.Components {
		if !component.Available || component.BaseAmountExact == "" {
			continue
		}
		value, err := decimal.NewFromString(component.BaseAmountExact)
		if err != nil {
			return decimal.Zero, &domain.Error{Code: domain.ErrIntegrity, Field: "amount", Message: "stored valuation amount is invalid"}
		}
		total = total.Add(value)
	}
	return total, nil
}

func (v *ValuationService) contextErr() error {
	if v.readContext != nil {
		return v.readContext.Err()
	}
	return nil
}
