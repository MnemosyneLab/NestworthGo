package i18n

func init() {
	for id, row := range map[MessageID][4]string{
		LedgerChangeType:         {"Type of change", "変更の種類", "变动类型", "變動類型"},
		LedgerBuyOrSell:          {"Buy or sell", "購入または売却", "买入或卖出", "買入或賣出"},
		LedgerTradeSide:          {"Side", "売買区分", "方向", "方向"},
		LedgerQuantityAdjustment: {"Investment quantity adjustment", "投資数量の調整", "投资数量调整", "投資數量調整"},
		LedgerPreview:            {"Preview", "プレビュー", "预览", "預覽"},
		LedgerConfirm:            {"Confirm", "確認", "确认", "確認"},
	} {
		englishCatalog[id], japaneseCatalog[id], simplifiedChineseCatalog[id], traditionalChineseCatalog[id] = row[0], row[1], row[2], row[3]
	}
}
