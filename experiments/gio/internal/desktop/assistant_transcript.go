package desktop

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/assistant"
)

// A bounded transcript is already owned by Runtime. Render common Markdown
// blocks with existing Gio typography; provider links/HTML are inert text, not
// browser or shell commands. The original response remains in saved history.
type assistantBlockKind uint8

const (
	assistantParagraph assistantBlockKind = iota
	assistantHeading
	assistantBullet
	assistantCode
	assistantQuote
	assistantTable
)

type assistantBlock struct {
	kind  assistantBlockKind
	text  string
	cells [][]string
}

// Normalize paired inline Markdown delimiters without changing numbers, code,
// link destinations or embedded identifier underscores. Raw HTML and links
// remain inert text; no parser callback can open a URL or run code.
func assistantInline(text string) string { return assistantInlineDepth(text, 0) }
func assistantInlineDepth(text string, depth int) string {
	if depth >= 4 {
		return text
	}
	var out strings.Builder
	for i := 0; i < len(text); {
		// Link destinations and HTML/autolinks remain exact, inert literals.
		if text[i] == '[' {
			if link := strings.Index(text[i:], "]("); link >= 0 {
				start := i + link + 2
				if end := strings.IndexByte(text[start:], ')'); end >= 0 {
					last := start + end + 1
					out.WriteString(text[i:last])
					i = last
					continue
				}
			}
		}
		if text[i] == '<' {
			if end := strings.IndexByte(text[i:], '>'); end >= 0 {
				last := i + end + 1
				out.WriteString(text[i:last])
				i = last
				continue
			}
		}
		if text[i] == '\\' && i+1 < len(text) && strings.ContainsRune("\\`*_~|[]()#>", rune(text[i+1])) {
			out.WriteByte(text[i+1])
			i += 2
			continue
		}
		matched := false
		for _, mark := range []string{"**", "__", "`", "*", "_"} {
			if !strings.HasPrefix(text[i:], mark) {
				continue
			}
			start := i + len(mark)
			// Do not reinterpret half of an unmatched bold/code delimiter as
			// a single-emphasis opener.
			if len(mark) == 1 && (mark == "*" || mark == "_") && ((i > 0 && text[i-1] == mark[0]) || (start < len(text) && text[start] == mark[0])) {
				continue
			}
			if start >= len(text) {
				continue
			}
			first, _ := utf8.DecodeRuneInString(text[start:])
			if unicode.IsSpace(first) {
				continue
			}
			if strings.HasPrefix(mark, "_") && i > 0 {
				prior, _ := utf8.DecodeLastRuneInString(text[:i])
				if unicode.IsLetter(prior) || unicode.IsDigit(prior) {
					continue
				}
			}
			end := assistantClosingMark(text, start, mark)
			if end <= start {
				continue
			}
			last, _ := utf8.DecodeLastRuneInString(text[start:end])
			if unicode.IsSpace(last) {
				continue
			}
			if strings.HasPrefix(mark, "_") && end+len(mark) < len(text) {
				after, _ := utf8.DecodeRuneInString(text[end+len(mark):])
				if unicode.IsLetter(after) || unicode.IsDigit(after) {
					continue
				}
			}
			if mark == "`" {
				out.WriteString(text[start:end])
			} else {
				out.WriteString(assistantInlineDepth(text[start:end], depth+1))
			}
			i = end + len(mark)
			matched = true
			break
		}
		if !matched {
			out.WriteByte(text[i])
			i++
		}
	}
	return out.String()
}

// Find only unescaped paired delimiters. A literal escaped asterisk cannot
// terminate an otherwise unclosed emphasis run.
func assistantClosingMark(text string, start int, mark string) int {
	for at := start; at < len(text); {
		index := strings.Index(text[at:], mark)
		if index < 0 {
			return -1
		}
		index += at
		slashes := 0
		for j := index - 1; j >= 0 && text[j] == '\\'; j-- {
			slashes++
		}
		adjacent := len(mark) == 1 && (mark == "*" || mark == "_") && ((index > 0 && text[index-1] == mark[0]) || (index+1 < len(text) && text[index+1] == mark[0]))
		if slashes%2 == 0 && !adjacent {
			return index
		}
		at = index + len(mark)
	}
	return -1
}

func assistantTableCells(line string) ([]string, bool) {
	line = strings.TrimSpace(line)
	if !strings.Contains(line, "|") {
		return nil, false
	}
	var cells []string
	var cell strings.Builder
	code := false
	for i := 0; i < len(line); i++ {
		b := line[i]
		if b == '\\' && i+1 < len(line) && line[i+1] == '|' {
			cell.WriteByte('|')
			i++
			continue
		}
		if b == '`' {
			code = !code
		}
		if b == '|' && !code {
			cells = append(cells, strings.TrimSpace(cell.String()))
			cell.Reset()
			continue
		}
		cell.WriteByte(b)
	}
	cells = append(cells, strings.TrimSpace(cell.String()))
	if strings.HasPrefix(line, "|") {
		cells = cells[1:]
	}
	if strings.HasSuffix(line, "|") && !strings.HasSuffix(line, "\\|") {
		cells = cells[:len(cells)-1]
	}
	return cells, len(cells) > 1 && len(cells) <= 12
}
func assistantTableDivider(cells []string) bool {
	for _, cell := range cells {
		dash := strings.Trim(strings.TrimSpace(cell), ":")
		if len(dash) < 3 || strings.Trim(dash, "-") != "" {
			return false
		}
	}
	return len(cells) > 1
}
func assistantOrdered(line string) bool {
	i := 0
	for i < len(line) && i < 9 && line[i] >= '0' && line[i] <= '9' {
		i++
	}
	return i > 0 && i+1 < len(line) && (line[i] == '.' || line[i] == ')') && line[i+1] == ' '
}
func assistantBlocks(text string) []assistantBlock {
	var out []assistantBlock
	var lines []string
	code := false
	flush := func(kind assistantBlockKind) {
		if len(lines) > 0 {
			value := strings.Join(lines, "\n")
			if kind != assistantCode {
				value = assistantInline(value)
			}
			out = append(out, assistantBlock{kind: kind, text: value})
			lines = nil
		}
	}
	source := strings.Split(text, "\n")
	for i := 0; i < len(source); i++ {
		line := source[i]
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			if code {
				flush(assistantCode)
				code = false
			} else {
				flush(assistantParagraph)
				code = true
			}
			continue
		}
		if code {
			lines = append(lines, line)
			continue
		}
		if trimmed == "" {
			flush(assistantParagraph)
			continue
		}
		if i+1 < len(source) {
			headers, ok := assistantTableCells(line)
			divider, valid := assistantTableCells(source[i+1])
			if ok && valid && len(headers) == len(divider) && assistantTableDivider(divider) {
				flush(assistantParagraph)
				table := [][]string{headers}
				i++
				for i+1 < len(source) {
					row, valid := assistantTableCells(source[i+1])
					if !valid || len(row) != len(headers) {
						break
					}
					table = append(table, row)
					i++
				}
				for _, row := range table {
					for j := range row {
						row[j] = assistantInline(row[j])
					}
				}
				out = append(out, assistantBlock{kind: assistantTable, cells: table})
				continue
			}
		}
		if strings.HasPrefix(trimmed, "#") {
			head := strings.TrimLeft(trimmed, "#")
			if strings.HasPrefix(head, " ") {
				flush(assistantParagraph)
				out = append(out, assistantBlock{kind: assistantHeading, text: assistantInline(strings.TrimSpace(head))})
				continue
			}
		}
		if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") {
			flush(assistantParagraph)
			out = append(out, assistantBlock{kind: assistantBullet, text: "• " + assistantInline(trimmed[2:])})
			continue
		}
		if assistantOrdered(trimmed) {
			flush(assistantParagraph)
			out = append(out, assistantBlock{kind: assistantBullet, text: assistantInline(trimmed)})
			continue
		}
		if strings.HasPrefix(trimmed, "> ") {
			flush(assistantParagraph)
			quote := []string{strings.TrimPrefix(trimmed, "> ")}
			for i+1 < len(source) && strings.HasPrefix(strings.TrimSpace(source[i+1]), "> ") {
				i++
				quote = append(quote, strings.TrimPrefix(strings.TrimSpace(source[i]), "> "))
			}
			out = append(out, assistantBlock{kind: assistantQuote, text: assistantInline(strings.Join(quote, "\n"))})
			continue
		}
		lines = append(lines, line)
	}
	if code {
		flush(assistantCode)
	} else {
		flush(assistantParagraph)
	}
	return out
}

const assistantTableColumnMinWidth = 96

func assistantAnswerTable(gtx layout.Context, view ui.View, cells [][]string) layout.Dimensions {
	if len(cells) == 0 {
		return layout.Dimensions{}
	}
	columns := len(cells[0])
	stack := gtx.Constraints.Max.X < gtx.Dp(assistantTableColumnMinWidth)*columns
	return view.Surface(gtx, ui.SurfaceSpec{Fill: view.Colors.PageBackground}, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(8).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			var rows []layout.FlexChild
			for i, row := range cells {
				if stack && i == 0 && len(cells) > 1 {
					continue
				}
				if i > 0 && (i > 1 || !stack) {
					rows = append(rows, layout.Rigid(view.Hairline))
				}
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					var fields []layout.FlexChild
					for j, value := range row {
						if stack && i > 0 {
							fields = append(fields, layout.Rigid(view.Body(ui.TextCaptionStrong, cells[0][j], view.Colors.SecondaryInk)), layout.Rigid(view.Body(ui.TextBody, value, view.Colors.Ink)))
						} else {
							style := ui.TextBody
							if i == 0 {
								style = ui.TextCaptionStrong
							}
							fields = append(fields, layout.Flexed(1, view.Body(style, value, view.Colors.Ink)))
						}
					}
					if stack && i > 0 {
						return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(4)}.Layout(gtx, fields...)
					}
					return layout.Flex{Gap: gtx.Dp(8)}.Layout(gtx, fields...)
				}))
			}
			return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(8)}.Layout(gtx, rows...)
		})
	})
}
func assistantAnswer(gtx layout.Context, view ui.View, text string) layout.Dimensions {
	var rows []layout.FlexChild
	for _, block := range assistantBlocks(text) {
		switch block.kind {
		case assistantHeading:
			rows = append(rows, layout.Rigid(view.Body(ui.TextHeading, block.text, view.Colors.Ink)))
		case assistantCode, assistantQuote:
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return view.Surface(gtx, ui.SurfaceSpec{Fill: view.Colors.PageBackground}, func(gtx layout.Context) layout.Dimensions {
					return layout.UniformInset(8).Layout(gtx, view.Body(ui.TextBody, block.text, view.Colors.Ink))
				})
			}))
		case assistantTable:
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return assistantAnswerTable(gtx, view, block.cells) }))
		default:
			rows = append(rows, layout.Rigid(view.Body(ui.TextBody, block.text, view.Colors.Ink)))
		}
	}
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(8)}.Layout(gtx, rows...)
}

type assistantToolKey struct {
	run   string
	index int
}
type assistantToolDisclosure struct {
	button widget.Clickable
	open   bool
}

func assistantOperationLabel(state string) i18n.MessageID {
	switch state {
	case "running", "committing", "pending":
		return i18n.AssistantOperationRunning
	case "succeeded", "success":
		return i18n.AssistantOperationSucceeded
	case "cancelled":
		return i18n.AssistantCancelled
	case "failed", "error":
		return i18n.AssistantOperationFailed
	default:
		return i18n.AssistantOperationUnverified
	}
}
func (a *desktopAssistant) toolDetail(gtx layout.Context, view ui.View, runID string, index int, tool assistant.ToolProgress) layout.Dimensions {
	if a.toolDetails == nil {
		a.toolDetails = make(map[assistantToolKey]*assistantToolDisclosure)
	}
	key := assistantToolKey{runID, index}
	d := a.toolDetails[key]
	if d == nil {
		d = new(assistantToolDisclosure)
		a.toolDetails[key] = d
	}
	if d.button.Clicked(gtx) {
		d.open = !d.open
	}
	l := view.Language
	label := fmt.Sprintf("%s · %s", tool.Source, l.Text(assistantOperationLabel(tool.State)))
	rows := []layout.FlexChild{layout.Rigid(view.ButtonOf(&d.button, ui.ButtonSpec{Variant: ui.ButtonOutline, Size: ui.ButtonSmall, Fill: true, Title: label, Toggle: true, Selected: d.open}))}
	if d.open {
		for _, entry := range []struct {
			label     i18n.MessageID
			text      string
			truncated bool
		}{{i18n.AssistantToolInput, tool.Input, tool.InputTruncated}, {i18n.AssistantToolOutput, tool.Output, tool.OutputTruncated}} {
			if entry.text == "" {
				continue
			}
			rows = append(rows, layout.Rigid(view.Body(ui.TextCaptionStrong, l.Text(entry.label), view.Colors.Ink)), layout.Rigid(view.Body(ui.TextCaption, entry.text, view.Colors.SecondaryInk)))
			if entry.truncated {
				rows = append(rows, layout.Rigid(view.Body(ui.TextCaption, l.Text(i18n.AssistantToolTruncated), view.Colors.SecondaryInk)))
			}
		}
	}
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(6)}.Layout(gtx, rows...)
}
