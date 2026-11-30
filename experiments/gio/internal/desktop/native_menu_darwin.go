//go:build darwin && !ios && cgo

package desktop

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework UniformTypeIdentifiers
#include <stdlib.h>
#include "native_menu_darwin.h"
*/
import "C"

import (
	"log/slog"
	"runtime/cgo"
	"unsafe"

	"gioui.org/app"
)

const nativeWindowCloseNotification = true

func prepareNativeApplication() { C.nestworthPrepareNativeApplication() }

//export nestworthNativeWindowClosed
func nestworthNativeWindowClosed(token C.uint64_t) {
	// The AppKit callback only latches the channel. It never calls back into
	// Gio, blocks on Event(), or runs any database shutdown on the main queue.
	reportNativeWindowClosed(uint64(token))
}

func nativeMenuView(event app.ViewEvent) (uintptr, bool) {
	view, ok := event.(app.AppKitViewEvent)
	return view.View, ok
}

func attachNativeMenu(token uint64, view uintptr) {
	C.nestworthAttachNativeMenu(C.uint64_t(token), C.uintptr_t(view))
}

func detachNativeMenu(token uint64) { C.nestworthDetachNativeMenu(C.uint64_t(token)) }

// RequestClose is called only after the frame is submitted. The Darwin
// bridge enqueues the ordinary AppKit window close rather than synchronously
// entering Gio's native event driver with another event still in flight.
func (m *nativeMenu) RequestClose(_ *app.Window) {
	C.nestworthRequestNativeClose(C.uint64_t(m.token))
}

func cStrings(values ...string) ([]*C.char, func()) {
	result := make([]*C.char, len(values))
	for i, value := range values {
		result[i] = C.CString(value)
	}
	return result, func() {
		for _, value := range result {
			C.free(unsafe.Pointer(value))
		}
	}
}

func publishNativeMenu(labels, name, version, build, credits string) {
	values, free := cStrings(labels, name, version, build, credits)
	defer free()
	C.nestworthPublishNativeMenu(values[0], values[1], values[2], values[3], values[4])
}

func promptNativeDialog(request desktopDialogRequest) (desktopDialogResult, error) {
	done := make(chan nativeDialogCallback, 1)
	token := cgo.NewHandle(done)
	defer token.Delete()
	values, free := cStrings(request.title, request.message, request.file, request.ext, request.accept, request.cancel)
	C.nestworthPromptNativeDialog(C.uintptr_t(token), C.int(request.kind),
		values[0], values[1], values[2], values[3], values[4], values[5])
	free()
	result := <-done
	if result.detached {
		// A redacted diagnostic distinguishes a native completion loss from
		// later backup or provider work. Never log the selected path.
		slog.Warn("native dialog detached without a completion")
	}
	return result.result, result.err
}

//export nestworthNativeDialogDone
func nestworthNativeDialogDone(token C.uintptr_t, status C.int, path *C.char) {
	done := cgo.Handle(token).Value().(chan nativeDialogCallback)
	selection := ""
	if status == 1 && path != nil {
		selection = C.GoString(path)
	}
	done <- decodeNativeDialogCallback(int(status), selection)
}
