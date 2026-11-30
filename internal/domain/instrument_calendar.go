package domain

import (
	"strings"
	"time"
)

// USEquityThanksgiving2026 is a full-day closure in the published Nasdaq,
// NYSE and Cboe U.S. equities schedules. The next day was an early close.
// https://www.nasdaqtrader.com/TraderNews.aspx?id=ETA2026-69
// https://www.nyse.com/trade/hours-calendars
// https://www.cboe.com/about/hours
const USEquityThanksgiving2026 = "2026-11-26"

// DefaultInstrumentClosedDate defines the default publication calendar by type.
// Crypto and other instruments have no default weekend closure.
func DefaultInstrumentClosedDate(kind InstrumentType, date string) bool {
	switch kind {
	case InstrumentStock, InstrumentETF, InstrumentMutualFund, InstrumentBankInvestmentProduct, InstrumentBond, InstrumentPreciousMetal:
		day, err := time.Parse("2006-01-02", date)
		return err == nil && (day.Weekday() == time.Saturday || day.Weekday() == time.Sunday)
	}
	return false
}

// InstrumentExchangeHoliday recognizes verified exchange closures for stocks
// and ETFs. Generic country labels and other markets need separate evidence.
func InstrumentExchangeHoliday(kind InstrumentType, market, date string) bool {
	if date != USEquityThanksgiving2026 || (kind != InstrumentStock && kind != InstrumentETF) {
		return false
	}
	switch strings.ToUpper(strings.TrimSpace(market)) {
	case "XNAS", "NASDAQ", "XNYS", "NYSE", "XASE", "AMEX", "ARCX", "ARCA", "BATS", "BZX", "EDGX":
		return true
	default:
		return false
	}
}

// InstrumentClosedCarry validates every date after an eligible anchor. It never
// supplies an opening price or fills a missing intervening trading day.
func InstrumentClosedCarry(instrument Instrument, from, to string, closures []InstrumentClosure) bool {
	if from == "" || to == "" || from > to {
		return false
	}
	if from == to {
		return DefaultInstrumentClosedDate(instrument.Type, to) || HasInstrumentClosure(instrument.ID, to, closures)
	}
	dates, err := InclusiveMarketDates(from, to)
	if err != nil {
		return false
	}
	market := ""
	if instrument.MarketCode != nil {
		market = *instrument.MarketCode
	}
	closed := map[string]bool{}
	for _, c := range closures {
		if c.InstrumentID == instrument.ID {
			closed[c.Date] = true
		}
	}
	for _, date := range dates {
		if date == from {
			continue
		}
		if !DefaultInstrumentClosedDate(instrument.Type, date) && !closed[date] && !InstrumentExchangeHoliday(instrument.Type, market, date) {
			return false
		}
	}
	return true
}

// HasInstrumentClosure matches a validated closure fact by instrument and date.
func HasInstrumentClosure(id InstrumentID, date string, closures []InstrumentClosure) bool {
	for _, c := range closures {
		if c.InstrumentID == id && c.Date == date {
			return true
		}
	}
	return false
}
