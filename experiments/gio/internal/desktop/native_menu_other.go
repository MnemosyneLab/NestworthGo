//go:build !darwin || ios || !cgo

package desktop

import (
	"gioui.org/app"
	"gioui.org/io/system"
)

const nativeWindowCloseNotification = false

func prepareNativeApplication()                                      {}
func nativeMenuView(app.ViewEvent) (uintptr, bool)                   { return 0, false }
func attachNativeMenu(uint64, uintptr)                               {}
func detachNativeMenu(uint64)                                        {}
func publishNativeMenu(labels, name, version, build, credits string) {}

// RequestClose must be called by the window event owner after submitting the
// frame. Keep Gio's ordinary driver close on other desktop platforms.
func (*nativeMenu) RequestClose(window *app.Window) { window.Perform(system.ActionClose) }
