package desktop

import (
	"image"
	"testing"
	"time"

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
	assertPageLabel(t, &h.router, "基础货币（USD） · 包含现金")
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
}
