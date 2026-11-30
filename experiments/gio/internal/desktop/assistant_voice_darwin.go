//go:build darwin && !ios && cgo

package desktop

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework AVFoundation -framework Foundation
#include "assistant_voice_darwin.h"
*/
import "C"

import (
	"context"
	"time"
	"unsafe"

	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/internal/assistant"
)

func platformAssistantVoice() assistantVoiceRecorder { return macAssistantVoice{} }

type macAssistantVoice struct{}

func (macAssistantVoice) record(ctx context.Context, stop <-chan struct{}, state func(i18n.MessageID)) ([]byte, int, error) {
	handle := C.nestworthVoiceCreate()
	if handle == 0 {
		return nil, 0, assistant.ErrUnavailable
	}
	defer C.nestworthVoiceRelease(handle)
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	permissionDeadline := time.Now().Add(30 * time.Second)
	recording := false
	var recordingDeadline time.Time
	for {
		switch C.nestworthVoiceState(handle) {
		case 0:
			if !time.Now().Before(permissionDeadline) {
				return nil, 0, assistant.ErrUnavailable
			}
		case 1:
			if !recording {
				recording = true
				recordingDeadline = time.Now().Add(120 * time.Second)
				state(i18n.AssistantVoiceRecording)
			}
			if !time.Now().Before(recordingDeadline) {
				C.nestworthVoiceStop(handle)
			}
		case 2:
			if ctx.Err() != nil {
				return nil, 0, ctx.Err()
			}
			size := int(C.nestworthVoiceSize(handle))
			duration := int(C.nestworthVoiceDuration(handle))
			if size <= 0 || size > assistant.MaxAudioBytes || duration < 1000 || duration > 120000 {
				return nil, 0, assistant.ErrBudget
			}
			audio := make([]byte, size)
			if int(C.nestworthVoiceCopy(handle, unsafe.Pointer(&audio[0]), C.size_t(size))) != size {
				clear(audio)
				return nil, 0, assistant.ErrUnavailable
			}
			return audio, duration, nil
		case 3, 4:
			return nil, 0, assistant.ErrUnavailable
		}
		select {
		case <-ctx.Done():
			C.nestworthVoiceCancel(handle)
			return nil, 0, ctx.Err()
		case <-stop:
			if !recording {
				return nil, 0, assistant.ErrUnavailable
			}
			C.nestworthVoiceStop(handle)
			stop = nil
		case <-ticker.C:
		}
	}
}
