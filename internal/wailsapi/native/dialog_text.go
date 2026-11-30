package native

import "github.com/waltwang/nestworth-go/internal/settings"

const (
	DialogSave           = "save"
	DialogOpen           = "open"
	DialogReplaceTitle   = "replace_title"
	DialogReplaceMessage = "replace_message"
	DialogReplace        = "replace"
	DialogCancel         = "cancel"
)

type localizedDialogText struct {
	en, zhCN, zhTW, ja string
}

func (text localizedDialogText) forLanguage(language settings.Language) string {
	switch language {
	case settings.LanguageZhCN:
		return text.zhCN
	case settings.LanguageZhTW:
		return text.zhTW
	case settings.LanguageJa:
		return text.ja
	default:
		return text.en
	}
}

var dialogLabels = map[string]localizedDialogText{
	BackupTitle:          {"Back up data", "备份数据", "備份資料", "データをバックアップ"},
	ExportTitle:          {"Export data", "导出数据", "匯出資料", "データをエクスポート"},
	RestoreTitle:         {"Restore from backup", "从备份恢复", "從備份還原", "バックアップから復元"},
	BackupFilter:         {"Nestworth Backup", "Nestworth 备份", "Nestworth 備份", "Nestworth バックアップ"},
	ExportFilter:         {"Nestworth JSON", "Nestworth JSON", "Nestworth JSON", "Nestworth JSON"},
	DialogSave:           {"Save", "保存", "儲存", "保存"},
	DialogOpen:           {"Open", "打开", "開啟", "開く"},
	DialogReplaceTitle:   {"Replace existing file?", "替换现有文件？", "取代現有檔案？", "既存のファイルを置き換えますか？"},
	DialogReplaceMessage: {"%s already exists. Replace it?", "%s 已存在。要替换它吗？", "%s 已存在。要取代它嗎？", "%s は既に存在します。置き換えますか？"},
	DialogReplace:        {"Replace", "替换", "取代", "置き換える"},
	DialogCancel:         {"Cancel", "取消", "取消", "キャンセル"},
}

// DialogText resolves the same platform dialog labels for all desktop shells.
func DialogText(key string, language settings.Language) string {
	if text, ok := dialogLabels[key]; ok {
		return text.forLanguage(language)
	}
	return key
}
