package desktop

import (
	"reflect"
	"testing"
)

func TestAssistantMarkdownFinancialBlocks(t *testing.T) {
	source := "# **Net worth**\n\n1. `USD` 12,345.6789\n- _Loss_: -1.00\n\n> **Known** subtotal\n> Not a complete valuation\n\n| Account | Amount |\n| :--- | ---: |\n| **A\\|B** | `-1.23456789` |\n| ledger_id | 2.5000 |\n\n```\nvalue = 1.2300 * 2\n```\n\n[details](https://example.com/_id_) <b>literal</b>"
	got := assistantBlocks(source)
	want := []assistantBlock{
		{kind: assistantHeading, text: "Net worth"},
		{kind: assistantBullet, text: "1. USD 12,345.6789"},
		{kind: assistantBullet, text: "• Loss: -1.00"},
		{kind: assistantQuote, text: "Known subtotal\nNot a complete valuation"},
		{kind: assistantTable, cells: [][]string{{"Account", "Amount"}, {"A|B", "-1.23456789"}, {"ledger_id", "2.5000"}}},
		{kind: assistantCode, text: "value = 1.2300 * 2"},
		{kind: assistantParagraph, text: "[details](https://example.com/_id_) <b>literal</b>"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("markdown blocks = %#v; want %#v", got, want)
	}
	if got := assistantInline("raw_id_suffix 2 * 3 **unclosed \\*literal\\*"); got != "raw_id_suffix 2 * 3 **unclosed *literal*" {
		t.Fatalf("literal spelling changed: %q", got)
	}
	malformed := assistantBlocks("A | B\nnot | divider\n1 | 2")
	if len(malformed) != 1 || malformed[0].kind != assistantParagraph {
		t.Fatalf("non-table content parsed as table: %+v", malformed)
	}
}
