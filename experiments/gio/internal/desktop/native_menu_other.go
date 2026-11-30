//go:build !darwin || ios || !cgo

package desktop

import "gioui.org/app"

func prepareNativeApplication()                                      {}
func nativeMenuView(app.ViewEvent) (uintptr, bool)                   { return 0, false }
func attachNativeMenu(uint64, uintptr)                               {}
func detachNativeMenu(uint64)                                        {}
func publishNativeMenu(labels, name, version, build, credits string) {}
