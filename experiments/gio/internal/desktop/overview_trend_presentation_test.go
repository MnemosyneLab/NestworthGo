package desktop

import (
	"testing"
	"time"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui/charts"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/settings"
)

func presentationTrend(days int, amount string) *domain.NetWorthTrend {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	trend := &domain.NetWorthTrend{
		StartDate: start.Format(time.DateOnly),
		EndDate:   start.AddDate(0, 0, days-1).Format(time.DateOnly),
		Currency:  "USD",
	}
	total := &domain.MoneyView{Amount: amount, Currency: "USD"}
	for i := range days {
		point := domain.NetWorthTrendPoint{LocalDate: start.AddDate(0, 0, i).Format(time.DateOnly)}
		point.DisplayValuation.NetWorth.Total = total
		trend.Points = append(trend.Points, point)
	}
	return trend
}

func TestOverviewTrendPresentationRefreshesWhenDataOrFormattingChanges(t *testing.T) {
	trend := presentationTrend(1, "1234.56")
	view := ui.View{Language: i18n.English, DateFormat: settings.DateFormatISO, DecimalSeparator: ".", GroupingSeparator: ","}
	var p overviewTrendPresentation
	first := p.lineSpec(view, trend)
	if again := p.lineSpec(view, trend); &first.Series[0].Points[0] != &again.Series[0].Points[0] {
		t.Fatal("unchanged snapshot and preferences must reuse formatted points")
	}

	for _, change := range []struct {
		name  string
		apply func(*ui.View)
		check func(charts.LineSpec) string
	}{
		{"language", func(v *ui.View) { v.Language = i18n.SimplifiedChinese }, func(s charts.LineSpec) string { return s.Label }},
		{"date", func(v *ui.View) { v.DateFormat = settings.DateFormatDayFirst }, func(s charts.LineSpec) string { return s.FormatTime(s.From) }},
		{"decimal", func(v *ui.View) { v.DecimalSeparator = "," }, func(s charts.LineSpec) string { return s.Series[0].Points[0].Text }},
		{"grouping", func(v *ui.View) { v.GroupingSeparator = " " }, func(s charts.LineSpec) string { return s.FormatValue(1234.56) }},
	} {
		before := change.check(p.lineSpec(view, trend))
		change.apply(&view)
		got := change.check(p.lineSpec(view, trend))
		want := change.check(overviewTrendSpec(view, trend))
		if got == before || got != want {
			t.Fatalf("%s: cached %q, uncached %q, prior %q", change.name, got, want, before)
		}
	}

	before := p.lineSpec(view, trend)
	after := p.lineSpec(view, presentationTrend(1, "4321.98"))
	if a, b := before.Series[0].Points[0], after.Series[0].Points[0]; a.ID != b.ID || a.Text == b.Text {
		t.Fatal("a refreshed snapshot for the same date must update displayed amounts")
	}
}

func BenchmarkOverviewTrendPresentation(b *testing.B) {
	view := ui.View{Language: i18n.English, DateFormat: settings.DateFormatISO, DecimalSeparator: ".", GroupingSeparator: ","}
	trend := presentationTrend(365, "1234.56")
	b.Run("Rebuild", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_ = overviewTrendSpec(view, trend)
		}
	})
	b.Run("Reuse", func(b *testing.B) {
		var p overviewTrendPresentation
		_ = p.lineSpec(view, trend)
		b.ReportAllocs()
		for b.Loop() {
			_ = p.lineSpec(view, trend)
		}
	})
}
