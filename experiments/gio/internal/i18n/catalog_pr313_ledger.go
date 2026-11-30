package i18n

func init() {
	for id, row := range map[MessageID][4]string{
		LedgerChangeType:                   {"Type of change", "変更の種類", "变动类型", "變動類型"},
		LedgerBuyOrSell:                    {"Buy or sell", "購入または売却", "买入或卖出", "買入或賣出"},
		LedgerTradeSide:                    {"Side", "売買区分", "方向", "方向"},
		LedgerInvestmentQuantityAdjustment: {"Investment quantity adjustment", "投資数量の調整", "投资数量调整", "投資數量調整"},
		LedgerFromHolding:                  {"From holding", "振替元の保有", "转出持仓", "轉出持倉"},
		LedgerQuantity:                     {"Quantity", "数量", "数量", "數量"},
		LedgerOptionalUnitCost:             {"Unit cost (optional)", "単価（任意）", "单位成本（可选）", "單位成本（選填）"},
		LedgerUnitCostHelp:                 {"Enter a non-negative decimal with up to 12 integer digits and 8 decimal places. Leave blank if unknown.", "整数部12桁、小数部8桁以内の非負の小数を入力してください。不明の場合は空欄にしてください。", "输入非负小数，最多 12 位整数和 8 位小数；未知时留空。", "輸入非負小數，最多 12 位整數和 8 位小數；未知時留空。"},
		LedgerQuantityAdjustment:           {"Quantity adjustment", "数量の調整", "数量调整", "數量調整"},
		LedgerPreview:                      {"Preview", "プレビュー", "预览", "預覽"},
		LedgerCapturedLocalTime:            {"Captured time: %s. Preview and confirmation keep this exact instant.", "取得時刻: %s。プレビューと確定ではこの時刻を保持します。", "已捕获时间：%s。预览与确认将保留这一精确时刻。", "已擷取時間：%s。預覽與確認將保留這一精確時刻。"},
		LedgerManualLocalTime:              {"Preview and confirmation use the local date and time shown above.", "プレビューと確定では上記の現地日付と時刻を使用します。", "预览与确认使用上方显示的本地日期和时间。", "預覽與確認使用上方顯示的本地日期與時間。"},
		LedgerConfirm:                      {"Confirm", "確認", "确认", "確認"},
	} {
		englishCatalog[id], japaneseCatalog[id], simplifiedChineseCatalog[id], traditionalChineseCatalog[id] = row[0], row[1], row[2], row[3]
	}
}
