//go:build !darwin || ios || !cgo

package desktop

// Linux is not the supported macOS voice-capture target. The assistant's
// ordinary chat remains available; microphone recording is explicitly absent.
func platformAssistantVoice() assistantVoiceRecorder { return nil }
