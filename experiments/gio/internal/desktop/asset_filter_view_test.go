package desktop

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/internal/domain"
	"github.com/waltwang/nestworth-go/internal/settings"
)

func TestAssetChangesCashAndDateFiltersReadBackTheirSelection(t *testing.T) {
	reader := &calendarFilterReader{
		account: domain.NewAccountID(), instrument: domain.NewInstrumentID(),
		secondary: domain.NewInstrumentID(), member: domain.NewMemberID(),
	}
	now := time.Date(2026, 9, 7, 12, 0, 0, 0, time.UTC)
	page := &assetChangesPage{ctx: t.Context(), reader: reader, clock: func() time.Time { return now }, invalidate: func() {}}
	t.Cleanup(page.workers.Wait)
	h := newShellHarnessWithPages(t, ledgerPages{assets: page})
	h.shell.prefs.saved.Language = settings.LanguageZhCN
	h.shell.prefs.saved.Appearance = settings.AppearanceDark
	h.size = image.Pt(900, 600)
	h.frame()
	click := func(label string) {
		t.Helper()
		h.click(label, false)
		for range 3 {
			page.workers.Wait()
			h.frame()
		}
	}
	click("资产变动")
	language := i18n.SimplifiedChinese
	helpName := language.Text(i18n.ReturnFilterRounding)
	helpText := language.Text(i18n.ReturnFilterRoundingHelp)
	more := assertPageLabel(t, &h.router, "更多筛选")
	summary := assertPageLabel(t, &h.router, "基础货币（USD） · 包含现金")
	reset := semanticBounds(t, &h.router, "恢复组合默认值", false)
	help := semanticBounds(t, &h.router, helpName, false)
	shortcuts := semanticBounds(t, &h.router, "最近 1 周", false)
	overlapRow := func(a, b image.Rectangle) bool { return a.Min.Y < b.Max.Y && b.Min.Y < a.Max.Y }
	for _, label := range []string{"范围", "开始日期", "结束日期"} {
		field := semanticBounds(t, &h.router, label, true)
		if field.Max.X > reset.Min.X || !overlapRow(field, help) || field.Max.Y > shortcuts.Min.Y {
			t.Fatalf("field %q %v should precede actions %v and %v above shortcuts %v", label, field, reset, help, shortcuts)
		}
	}
	if help.Min.X < reset.Max.X || shortcuts.Max.Y > more.Min.Y || !overlapRow(more, summary) {
		t.Fatalf("actions, shortcuts, and filter summary should have separate rows: reset=%v help=%v shortcuts=%v more=%v summary=%v", reset, help, shortcuts, more, summary)
	}
	query := page.current.query
	h.router.Source().Execute(key.FocusCmd{Tag: &page.filters.reset})
	h.frame()
	// Gio's window routes an unhandled Tab through MoveFocus.
	h.router.MoveFocus(key.FocusForward)
	h.frame()
	h.focused(&page.filters.roundingHelp)
	h.press(key.NameReturn)
	assertPageLabel(t, &h.router, helpText)
	panel := h.shell.overlay.Panel
	endDate := semanticBounds(t, &h.router, "结束日期", true)
	if !h.shell.overlay.ByKeyboard || panel.Overlaps(endDate) || panel.Min.X <= summary.Min.X {
		t.Fatalf("rounding guidance should open by keyboard clear of the date and beside the filter summary: panel=%v end=%v summary=%v", panel, endDate, summary)
	}
	h.press(key.NameEscape)
	h.focused(&page.filters.roundingHelp)
	if page.current.query != query || findPageLabel(&h.router, helpText) != nil {
		t.Fatal("rounding guidance changed the query or remained visible after Escape")
	}
	click("最近 1 周")
	click("上一周期")
	if got := page.current.query; got.From != "2026-08-24" || got.To != "2026-08-30" || !got.IncludeCash {
		t.Fatalf("previous week with default cash = %+v", got)
	}
	click("下一周期")
	click("更多筛选")
	h.click("估值", true)
	click("原生货币")
	h.click("现金", true)
	assertPageLabel(t, &h.router, "包含现金")
	click("不含现金")
	click("更多筛选")
	assertPageLabel(t, &h.router, "原生货币 · 不含现金")
	if got := page.current.query; got.From != "2026-08-31" || got.To != "2026-09-06" || got.Valuation != domain.ValuationNative || got.IncludeCash {
		t.Fatalf("restored week with selected valuation and cash = %+v", got)
	}
	click("恢复组合默认值")
	assertPageLabel(t, &h.router, "基础货币（USD） · 包含现金")
	if got := page.current.query; got.From != "2026-09-01" || got.To != "2026-09-06" || got.Valuation != domain.ValuationBase || !got.IncludeCash {
		t.Fatalf("portfolio defaults after reset = %+v", got)
	}
	for _, target := range []struct {
		label  string
		search string
		option string
		kind   domain.ScopeKind
		id     string
	}{
		{"账户", "brokerage", "Synthetic brokerage", domain.ScopeAccount, reader.account.String()},
		{"投资标的", "fund", "Synthetic fund", domain.ScopeInstrument, reader.instrument.String()},
	} {
		h.router.Source().Execute(key.FocusCmd{Tag: &page.filters.scope.Trigger})
		h.press(key.NameReturn)
		h.press(key.NameDownArrow)
		h.press(key.NameReturn)
		assertPageLabel(t, &h.router, language.Text(i18n.AnalysisScopeRequired))
		h.click(target.label, true)
		h.router.Queue(key.EditEvent{Text: target.search})
		h.frame()
		click(target.option)
		if got := page.current.query.Scope; got.Kind != target.kind || got.ID != target.id {
			t.Fatalf("searched %s scope = %+v", target.label, got)
		}
	}
}
