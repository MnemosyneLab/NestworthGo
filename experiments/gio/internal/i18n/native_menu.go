package i18n

// Order is the native_menu_darwin.h MenuLabel enum. All labels are localized
// from the same effective language as the shell; AppKit supplies dynamic
// system window names and Services items. The preview keeps its own brand.
func NativeMenuLabels(language Language, name string) []string {
	switch language {
	case SimplifiedChinese:
		return []string{name, "关于 " + name, "服务", "隐藏 " + name, "隐藏其他应用", "显示全部", "退出 " + name,
			"文件", "关闭", "编辑", "撤销", "重做", "剪切", "复制", "粘贴", "粘贴并匹配样式", "删除", "全选",
			"朗读", "开始朗读", "停止朗读", "视图", "切换全屏", "窗口", "最小化", "缩放", "全部置于顶层", "帮助", "了解更多"}
	case TraditionalChinese:
		return []string{name, "關於 " + name, "服務", "隱藏 " + name, "隱藏其他 App", "顯示全部", "結束 " + name,
			"檔案", "關閉", "編輯", "復原", "重做", "剪下", "拷貝", "貼上", "貼上並符合樣式", "刪除", "全選",
			"朗讀", "開始朗讀", "停止朗讀", "顯示", "切換全螢幕", "視窗", "最小化", "縮放", "將所有視窗移到最前面", "輔助說明", "進一步瞭解"}
	case Japanese:
		return []string{name, name + "について", "サービス", name + "を隠す", "ほかを隠す", "すべてを表示", name + "を終了",
			"ファイル", "閉じる", "編集", "取り消す", "やり直す", "カット", "コピー", "ペースト", "ペーストしてスタイルを合わせる", "削除", "すべてを選択",
			"読み上げ", "読み上げを開始", "読み上げを停止", "表示", "フルスクリーンを切り替える", "ウインドウ", "しまう", "拡大／縮小", "すべてを手前に移動", "ヘルプ", "詳しく見る"}
	default:
		return []string{name, "About " + name, "Services", "Hide " + name, "Hide Others", "Show All", "Quit " + name,
			"File", "Close", "Edit", "Undo", "Redo", "Cut", "Copy", "Paste", "Paste and Match Style", "Delete", "Select All",
			"Speech", "Start Speaking", "Stop Speaking", "View", "Toggle Full Screen", "Window", "Minimize", "Zoom", "Bring All to Front", "Help", "Learn More"}
	}
}
