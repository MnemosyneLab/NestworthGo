package accessibility

import "gioui.org/layout"

const pageInteractionKey = "nestworth.page-interaction"

type PageChoice struct {
	Key, Label         string
	Disabled, Selected bool
}

// PageInteraction is a host-local observation of a current frame control.
// Only audited presentation owners may register activation; the desktop
// additionally allowlists the exact picker pointers before exposing choices.
// Callbacks must be discarded after the same layout frame, never passed to AI.
type PageInteraction struct {
	RequiresFull bool
	Activate     func()
	Choose       func(string)
	SetValue     func(string) bool
	Choices      []PageChoice
}

type pageInteractions map[any]PageInteraction

func registerPageInteraction(gtx layout.Context, tag any, interaction PageInteraction) {
	if !gtx.Enabled() {
		return
	}
	if state, ok := gtx.Values[pageInteractionKey].(pageInteractions); ok {
		state[tag] = interaction
	}
}
func RegisterPageActivate(gtx layout.Context, tag any, activate func()) {
	registerPageInteraction(gtx, tag, PageInteraction{Activate: activate})
}
func RegisterPageSelect(gtx layout.Context, tag any, choices []PageChoice, choose func(string)) {
	registerPageInteraction(gtx, tag, PageInteraction{Choose: choose, Choices: choices})
}
func RegisterPageValue(gtx layout.Context, tag any, set func(string) bool) {
	registerPageInteraction(gtx, tag, PageInteraction{SetValue: set})
}

func PageCaptureActive(gtx layout.Context) bool {
	_, ok := gtx.Values[pageInteractionKey].(pageInteractions)
	return ok
}

// Only explicitly audited business draft entry/review actions use this route.
func RegisterPageFullActivate(gtx layout.Context, tag any, activate func()) {
	registerPageInteraction(gtx, tag, PageInteraction{Activate: activate, RequiresFull: true})
}
