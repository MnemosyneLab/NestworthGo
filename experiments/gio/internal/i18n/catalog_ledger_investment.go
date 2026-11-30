package i18n

func init() {
	for id, copy := range map[MessageID][4]string{
		LedgerInvestmentNoAccounts: {"No eligible investment accounts or holdings for this change.", "この変更に使用できる投資口座または保有資産がありません。", "没有可用于此变动的投资账户或持仓。", "沒有可用於此變動的投資帳戶或持倉。"},
		LedgerSettlementAccount:    {"Settlement account", "決済口座", "结算账户", "結算帳戶"},
		LedgerInlineInstrumentHelp: {"Creating an instrument saves it separately in the directory. Cancelling this investment change will not remove the saved instrument.", "銘柄の作成はディレクトリに別途保存されます。この投資変更をキャンセルしても、保存された銘柄は削除されません。", "创建标的会单独保存到目录。取消此次投资变动不会移除已保存的标的。", "建立標的會單獨儲存到目錄。取消此次投資變動不會移除已儲存的標的。"},
	} {
		englishCatalog[id], japaneseCatalog[id], simplifiedChineseCatalog[id], traditionalChineseCatalog[id] = copy[0], copy[1], copy[2], copy[3]
	}
}
