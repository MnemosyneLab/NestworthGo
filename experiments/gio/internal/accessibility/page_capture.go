package accessibility

import (
	"image"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
)

// PageElement is a deliberately limited host observation from one laid-out
// business subtree. Unlike an accessibility element, it has no editable value
// or action entry point. Control identity remains host-local and is used only
// to match the finite presentation control allowlist, never serialized.
type PageElement struct {
	ID, Parent        uint64
	Role              role
	Name, Value       string
	Enabled, Selected bool
	Control           any
	Interaction       PageInteraction
}

const (
	PageRoleText     = staticText
	PageRoleGroup    = group
	PageRoleButton   = button
	PageRolePicker   = popupButton
	PageRoleEditor   = textField
	PageRoleTextArea = textArea
	PageRoleList     = list
	PageRoleSheet    = sheet
	PageRoleCheckbox = checkbox
	PageRoleRadio    = radioButton
)

// CapturePage records a single subtree once and reuses the same draw ops for
// the live window and a separate semantic router. It does not replay UI events,
// alter native accessibility ownership or include any sibling/subsequent sheet.
func CapturePage(gtx layout.Context, draw layout.Widget) (layout.Dimensions, []PageElement) {
	source := forContext(gtx)
	captureContext := gtx
	// A frame-scoped collector shares no callbacks with the native bridge.
	captureContext.Values = make(map[string]any, len(gtx.Values)+2)
	for key, value := range gtx.Values {
		captureContext.Values[key] = value
	}
	interactions := make(pageInteractions)
	captureContext.Values[pageInteractionKey] = interactions
	if source == nil {
		source = new(frame)
		captureContext = source.start(captureContext, request{})
	}
	recording := op.Record(gtx.Ops)
	dims := draw(captureContext)
	call := recording.Stop()
	call.Add(gtx.Ops)
	var ops op.Ops
	call.Add(&ops)
	var router input.Router
	router.Frame(&ops)
	nodes := router.AppendSemantics(nil)
	if len(nodes) == 0 {
		return dims, nil
	}
	collector := frame{bindings: source.bindings, targets: make(map[uint64]binding)}
	entries := collector.collect(nil, nodes[0].Children, 0, image.Rectangle{Max: gtx.Constraints.Max}, false)
	out := make([]PageElement, 0, min(len(entries), 256))
	for _, e := range entries {
		if len(out) >= 256 {
			break
		}
		if e.Role == textField || e.Role == textArea {
			// Even unmasked fields may contain a freshly entered credential or
			// private draft. Never include their values in this capture.
			e.Value = ""
		}
		out = append(out, PageElement{ID: e.ID, Parent: e.Parent, Role: e.Role, Name: e.Name, Value: e.Value, Enabled: e.Enabled, Selected: e.Selected, Control: collector.targets[e.ID].tag, Interaction: interactions[collector.targets[e.ID].tag]})
	}
	return dims, out
}
