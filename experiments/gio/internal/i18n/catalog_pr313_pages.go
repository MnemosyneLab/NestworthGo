package i18n

func init() {
	for id, row := range map[MessageID][4]string{
		LedgerDescription:              {"Review and correct ledger activity for income, expenses, transfers, FX, purchases, valuations, and debt while preserving the audit trail.", "監査証跡を保持しながら、収入、支出、振替、為替、購入、評価額、負債の台帳活動を確認・修正できます。", "查看并修正收入、支出、转账、换汇、买卖、估值及债务账务记录，同时保留审计轨迹。", "檢視並修正收入、支出、轉帳、換匯、買賣、估值及債務帳務記錄，同時保留稽核軌跡。"},
		LedgerDetails:                  {"Details", "詳細", "详情", "詳情"},
		LedgerSummary:                  {"Summary", "概要", "摘要", "摘要"},
		LedgerFixChange:                {"Fix change", "変更を修正", "修正变动", "修正變動"},
		LedgerFix:                      {"Fix", "修正", "修正", "修正"},
		LedgerUndo:                     {"Undo", "取り消す", "撤销", "撤銷"},
		HealthHealthyTitle:             {"All data is healthy", "すべてのデータは正常です", "所有数据均健康", "所有資料均健康"},
		HealthHealthyEvidence:          {"Required valuations are available and snapshots are current.", "必要な評価額が利用でき、スナップショットは最新です。", "所需估值可用，快照已更新。", "所需估值可用，快照已更新。"},
		HealthHealthyThrough:           {"Market data is complete through %s. Required valuations are available and snapshots are current.", "%s までの市場データが完全です。必要な評価額が利用でき、スナップショットは最新です。", "行情数据完整至 %s。所需估值可用，快照已更新。", "行情資料完整至 %s。所需估值可用，快照已更新。"},
		HealthCheckAgain:               {"Check again", "再確認", "再次检查", "再次檢查"},
		WealthAllocationTitle:          {"Asset allocation", "資産配分", "资产配置", "資產配置"},
		WealthAllocationScope:          {"Shares of valued, included assets only. Debt is separate. Incomplete estimates can understate the full allocation. · Assets only; original currency amounts converted to base currency · %s", "評価済みの対象資産のみの構成比です。負債は別です。不完全な推定値は全体の配分を過小に示す可能性があります。· 資産のみ。元の通貨を基準通貨に換算 · %s", "仅计算已估值且纳入的资产占比。负债单独计算；估值不完整时可能低估完整配置。· 仅资产，原币金额转换为本位币 · %s", "僅計算已估值且納入的資產占比。負債單獨計算；估值不完整時可能低估完整配置。· 僅資產，原幣金額轉換為本位幣 · %s"},
		SettingsSystemTimezoneResolved: {"System timezone resolves to %s", "システムのタイムゾーン: %s", "系统时区解析为 %s", "系統時區解析為 %s"},
		OverviewCoverageComplete:       {"Valuation coverage complete", "評価額のカバレッジは完全", "估值覆盖完整", "估值涵蓋完整"},
		HealthDescription:              {"Diagnose incomplete market data locally. Providers are contacted only after you confirm Repair All.", "不完全な市場データをローカルで診断します。すべて修復を確認した後にのみプロバイダーに接続します。", "在本机诊断不完整的行情数据。仅在确认全部修复后联系提供商。", "在本機診斷不完整的行情資料。僅在確認全部修復後聯絡供應商。"},
		MarketDescription:              {"Manage instrument prices, FX rates and historical observations. Provider fetches run only when you ask.", "銘柄価格、為替レート、過去の観測データを管理します。プロバイダーからの取得は要求した場合にのみ実行されます。", "管理标的价格、汇率与历史观测数据。仅在您主动请求时从提供商获取。", "管理標的價格、匯率與歷史觀測資料。僅在您主動請求時從供應商取得。"},
	} {
		englishCatalog[id], japaneseCatalog[id], simplifiedChineseCatalog[id], traditionalChineseCatalog[id] = row[0], row[1], row[2], row[3]
	}
}
