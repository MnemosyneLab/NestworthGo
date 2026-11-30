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
	"runtime/cgo"
	"unsafe"

	"gioui.org/app"
)

func prepareNativeApplication() { C.nestworthPrepareNativeApplication() }

func nativeMenuView(event app.ViewEvent) (uintptr, bool) {
	view, ok := event.(app.AppKitViewEvent)
	return view.View, ok
}

func attachNativeMenu(token uint64, view uintptr) {
	C.nestworthAttachNativeMenu(C.uint64_t(token), C.uintptr_t(view))
}

func detachNativeMenu(token uint64) { C.nestworthDetachNativeMenu(C.uint64_t(token)) }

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

type nativeDialogCallback struct {
	result desktopDialogResult
	err    error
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
	return result.result, result.err
}

//export nestworthNativeDialogDone
func nestworthNativeDialogDone(token C.uintptr_t, status C.int, path *C.char) {
	done := cgo.Handle(token).Value().(chan nativeDialogCallback)
	var result nativeDialogCallback
	switch status {
	case 1:
		result.result.accepted = true
		if path != nil {
			result.result.path = C.GoString(path)
		}
	case 0: // cancel: an empty successful response
	default:
		result.err = errNativeDialogUnavailable
	}
	done <- result
}
