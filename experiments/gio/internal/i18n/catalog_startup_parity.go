package i18n

// First-launch guide and blocked-startup presentation in all desktop locales.
func init() {
	for id, row := range map[MessageID][4]string{
		OnboardingDuration:         {"Usually takes about one minute", "通常は 1 分程度で完了します", "通常约需一分钟", "通常約需一分鐘"},
		OnboardingGuideTitle:       {"Start your Household", "世帯を設定", "开始建立家庭账本", "開始建立家庭帳本"},
		OnboardingValueProposition: {"Build a clear household balance sheet and keep it on this device.", "世帯の資産と負債を整理し、この端末に保存します。", "建立清晰的家庭资产负债表，并保存在这台设备上。", "建立清楚的家庭資產負債表，並儲存在這部裝置上。"},
		OnboardingPrivacyGuide:     {"Nestworth is local-first. Your financial data stays in the local application unless you choose otherwise.", "Nestworth はデータを端末に保存します。ご自身で共有を選択しない限り、財務データはアプリの外に送信されません。", "Nestworth 优先在本机保存数据。除非您主动选择共享，财务数据不会离开本地应用。", "Nestworth 優先在本機儲存資料。除非您主動選擇共享，財務資料不會離開本機應用程式。"},
		OnboardingNextStepGuide:    {"After this, add your first account so the overview has something useful to show.", "最初の口座を追加すると、概要に資産と負債が表示されます。", "完成后，添加第一个账户，概览即可展示资产和负债。", "完成後，新增第一個帳戶，概覽即可顯示資產和負債。"},
		OnboardingGuideDescription: {"Create one local balance sheet and add the people whose ownership you want to track.", "この端末に貸借対照表を作成し、資産の持分を記録するメンバーを追加します。", "创建一个本地资产负债表，并添加需要参与所有权分配的成员。", "建立一個本機資產負債表，並新增需要參與所有權分配的成員。"},
		OnboardingNameHint:         {"Household can mean one person, a couple, or a family. Use the name that makes sense to you.", "個人、夫婦、家族など、ご自身に合った名前を付けてください。", "家庭可以是个人、伴侣或家人。使用适合自己的名称。", "家庭可以是個人、伴侶或家人。使用適合自己的名稱。"},
		OnboardingCurrencyHint:     {"This is the currency used to present totals. It can be difficult to change after accounts are created.", "合計の表示に使う通貨です。口座を作成した後は変更が難しい場合があります。", "用于显示资产总额的货币。创建账户后可能难以更改。", "用於顯示資產總額的貨幣。建立帳戶後可能難以變更。"},
		OnboardingHistoryGuide:     {"History starts today with an empty balance sheet. You can choose an earlier start date to record past activity.", "履歴は本日、残高ゼロから始まります。過去の取引を入力する場合は、以前の開始日を選択できます。", "历史从今天的空资产负债表开始。也可以选择更早的开始日期，记录过去的活动。", "歷史從今天的空資產負債表開始。也可以選擇更早的開始日期，記錄過去的活動。"},
		OnboardingMemberHint:       {"Add at least one member. You can add more later from Members.", "メンバーを 1 人以上追加してください。あとからメンバー画面でも追加できます。", "至少添加一名成员；创建后仍可在“成员”页面继续添加。", "至少新增一名成員；建立後仍可在「成員」頁面繼續新增。"},
		OnboardingGetStarted:       {"Get started", "始める", "开始使用", "開始使用"},
		StartupUpgradeTitle:        {"Database upgrade required", "データベースの更新が必要", "需要升级数据库", "需要升級資料庫"},
		StartupUpgradeGuidance:     {"Open the file with a compatible version of Nestworth. Restore remains available if you have a verified backup.", "互換性のある Nestworth で開いてください。検証済みのバックアップがあれば復元できます。", "请使用兼容版本的 Nestworth 打开文件。如果有经过验证的备份，仍可恢复。", "請使用相容版本的 Nestworth 開啟檔案。如果有經過驗證的備份，仍可還原。"},
		StartupNewerTitle:          {"Newer database version", "新しいデータベースバージョン", "较新的数据库版本", "較新的資料庫版本"},
		StartupNewerGuidance:       {"Open this file with a compatible or newer Nestworth build. Restore remains available if you have a matching backup.", "互換性のある、または新しい Nestworth で開いてください。対応するバックアップがあれば復元できます。", "请使用兼容或较新版本的 Nestworth 打开此文件。如果有匹配的备份，仍可恢复。", "請使用相容或較新版本的 Nestworth 開啟此檔案。如果有相符的備份，仍可還原。"},
		StartupIntegrityTitle:      {"Database integrity check failed", "データベースの整合性チェックに失敗", "数据库完整性检查失败", "資料庫完整性檢查失敗"},
		StartupIntegrityGuidance:   {"Keep the original file. Restore a verified backup or check the file before reopening the application.", "元のファイルを保持してください。検証済みバックアップを復元するか、再起動前にファイルを確認してください。", "保留原文件。恢复经过验证的备份，或检查文件后重新打开应用。", "保留原始檔案。還原經過驗證的備份，或檢查檔案後重新開啟應用程式。"},
		StartupInUseTitle:          {"Ledger already open", "台帳はすでに開かれています", "账本已打开", "帳本已開啟"},
		StartupInUseGuidance:       {"This instance cannot restore or write the ledger. Quit it and close the other window before reopening.", "このインスタンスから台帳の復元や書き込みはできません。終了して、他のウィンドウを閉じてから開き直してください。", "此实例不能恢复或写入账本。退出此实例，关闭另一个窗口后再重新打开。", "此執行個體不能還原或寫入帳本。結束此執行個體，關閉另一個視窗後再重新開啟。"},
		StartupRecoveryTitle:       {"Restore requires attention", "復元の確認が必要", "恢复需要处理", "還原需要處理"},
		StartupRecoveryGuidance:    {"Do not open or replace the files manually while recovery is pending. Reopen after checking the recovery state.", "復元が保留中はファイルを手動で開いたり置換したりしないでください。状態を確認してから開き直してください。", "恢复尚未完成时不要手动打开或替换文件。检查恢复状态后再重新打开。", "還原尚未完成時不要手動開啟或取代檔案。檢查還原狀態後再重新開啟。"},
		StartupUnavailableTitle:    {"Database unavailable", "データベースを利用できません", "数据库不可用", "資料庫無法使用"},
		StartupUnavailableGuidance: {"Check the profile location and permissions, or restore a verified backup if recovery is available.", "プロファイルの場所とアクセス権を確認するか、復元が可能な場合は検証済みバックアップを復元してください。", "检查配置目录和权限，或在恢复功能可用时恢复经过验证的备份。", "檢查設定目錄和權限，或在還原功能可用時還原經過驗證的備份。"},
		StartupSchemaSupported:     {"Found schema %d; supported schemas: %s (current: %d).", "検出したスキーマ: %d、対応スキーマ: %s（現在: %d）。", "检测到 schema %d；支持 %s（当前：%d）。", "偵測到 schema %d；支援 %s（目前：%d）。"},
		StartupWritesBlocked:       {"The ledger remains blocked from business writes. Recovery requires explicit confirmation and reopening the same profile.", "台帳への財務データの書き込みはできません。復元には明示的な確認と同じプロファイルの再起動が必要です。", "账本业务写入仍受阻。恢复需明确确认，并重新打开同一配置。", "帳本業務寫入仍受阻。還原需明確確認，並重新開啟同一設定。"},
		StartupQuitReopen:          {"Quit and reopen", "終了して開き直す", "退出并重新打开", "結束並重新開啟"},
		StartupDiagnosis:           {"Diagnostic information", "診断情報", "诊断信息", "診斷資訊"},
		StartupDiagnosisHelp:       {"Use this reason code when reporting a startup problem. No household values or file paths are included.", "起動時の問題を報告する際はこの理由コードを使用してください。世帯情報やファイルパスは含まれません。", "报告启动问题时可使用此原因代码。不包含家庭数据或文件路径。", "回報啟動問題時可使用此原因代碼。不包含家庭資料或檔案路徑。"},
	} {
		englishCatalog[id], japaneseCatalog[id], simplifiedChineseCatalog[id], traditionalChineseCatalog[id] = row[0], row[1], row[2], row[3]
	}
}
