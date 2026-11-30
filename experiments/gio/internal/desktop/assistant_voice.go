package desktop

import (
	"context"
	"encoding/base64"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/ui"
	"github.com/waltwang/nestworth-go/internal/assistant"
)

const assistantWAVFormat = "wav"

type assistantVoiceRecorder interface {
	record(context.Context, <-chan struct{}, func(i18n.MessageID)) ([]byte, int, error)
}

type assistantVoiceState struct {
	recorder                  assistantVoiceRecorder
	cancel                    context.CancelFunc
	stop                      chan struct{}
	events                    <-chan assistantVoiceEvent
	finished                  <-chan struct{}
	state, notice             i18n.MessageID
	epoch, conversation       string
	revision                  uint64
	startButton, cancelButton widget.Clickable
	focus                     bool
}

type assistantVoiceEvent struct {
	state i18n.MessageID
	text  string
	done  bool
}

func (a *desktopAssistant) startVoice() {
	v := &a.voice
	if !v.drained() {
		return
	}
	if v.cancel != nil || v.recorder == nil || a.runtime == nil || !a.status.Available || a.running() || a.pending != nil {
		return
	}
	ctx, cancel := context.WithCancel(a.ctx)
	events := make(chan assistantVoiceEvent, 4)
	finished := make(chan struct{})
	v.finished = finished
	stop := make(chan struct{})
	status, selected, recorder := a.status, a.selected, v.recorder
	v.cancel, v.events, v.stop = cancel, events, stop
	v.state, v.notice = i18n.AssistantVoicePermission, i18n.NoMessage
	v.epoch, v.revision, v.conversation = status.Epoch, status.Revision, selected
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		defer func() {
			close(finished)
			if a.invalidate != nil {
				a.invalidate()
			}
		}()
		defer cancel()
		publish := func(e assistantVoiceEvent) {
			select {
			case events <- e:
			case <-ctx.Done():
			}
			if a.invalidate != nil {
				a.invalidate()
			}
		}
		audio, duration, err := recorder.record(ctx, stop, func(state i18n.MessageID) { publish(assistantVoiceEvent{state: state}) })
		defer clear(audio)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			publish(assistantVoiceEvent{state: i18n.AssistantVoiceFailed, done: true})
			return
		}
		if len(audio) == 0 || len(audio) > assistant.MaxAudioBytes || duration < 1000 || duration > 120000 {
			publish(assistantVoiceEvent{state: i18n.AssistantVoiceFailed, done: true})
			return
		}
		publish(assistantVoiceEvent{state: i18n.AssistantVoiceTranscribing})
		text, err := a.runtime.Transcribe(ctx, assistant.AudioInput{Epoch: status.Epoch, Revision: status.Revision, Audio: base64.StdEncoding.EncodeToString(audio), Format: assistantWAVFormat, DurationMS: duration})
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			publish(assistantVoiceEvent{state: i18n.AssistantVoiceFailed, done: true})
			return
		}
		publish(assistantVoiceEvent{text: text, done: true})
	}()
}

func (v *assistantVoiceState) drained() bool {
	if v.finished == nil {
		return true
	}
	select {
	case <-v.finished:
		v.finished = nil
		return true
	default:
		return false
	}
}

func (a *desktopAssistant) cancelVoice() {
	v := &a.voice
	if v.cancel != nil {
		v.cancel()
	}
	v.cancel, v.stop, v.events = nil, nil, nil
	v.state = i18n.NoMessage
}

func (a *desktopAssistant) updateVoice() {
	v := &a.voice
	if v.events == nil {
		v.drained()
		return
	}
	if !a.open || !a.status.Available || a.status.Epoch != v.epoch || a.status.Revision != v.revision || a.selected != v.conversation || a.running() {
		a.cancelVoice()
		return
	}
	for {
		select {
		case e := <-v.events:
			v.state = e.state
			if e.done {
				if e.text != "" {
					text := a.prompt.Text()
					if strings.TrimSpace(text) != "" {
						text += " "
					}
					a.prompt.Editor.SetText(text + e.text)
					v.focus = true
				}
				if e.state != i18n.NoMessage {
					v.notice = e.state
				}
				a.cancelVoice()
				return
			}
		default:
			return
		}
	}
}

func (a *desktopAssistant) voiceControls(gtx layout.Context, view ui.View) layout.Dimensions {
	v := &a.voice
	l := view.Language
	if v.focus {
		v.focus = false
		gtx.Execute(key.FocusCmd{Tag: &a.prompt.Editor})
	}
	if v.recorder == nil {
		return layout.Dimensions{}
	}
	label := i18n.AssistantVoiceStart
	if v.state == i18n.AssistantVoiceRecording {
		label = i18n.AssistantVoiceStop
	}
	input := gtx
	if a.pending != nil || a.running() || !a.status.Available || (v.cancel == nil && !v.drained()) || (v.state != i18n.NoMessage && v.state != i18n.AssistantVoiceRecording) {
		input = input.Disabled()
	}
	if v.startButton.Clicked(input) {
		if v.state == i18n.AssistantVoiceRecording && v.stop != nil {
			close(v.stop)
			v.stop = nil
			v.state = i18n.AssistantVoiceTranscribing
		} else {
			a.startVoice()
		}
		gtx.Execute(op.InvalidateCmd{})
	}
	if v.cancelButton.Clicked(gtx) {
		a.cancelVoice()
		gtx.Execute(op.InvalidateCmd{})
	}
	rows := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return view.ButtonOf(&v.startButton, ui.ButtonSpec{Variant: ui.ButtonOutline, Size: ui.ButtonSmall, Title: l.Text(label)})(input)
	})}
	if v.cancel != nil {
		rows = append(rows, layout.Rigid(view.Body(ui.TextCaption, l.Text(v.state), view.Colors.SecondaryInk)), layout.Rigid(view.Button(&v.cancelButton, l.Text(i18n.AssistantVoiceCancel))))
	}
	if v.notice != i18n.NoMessage {
		rows = append(rows, layout.Rigid(view.Body(ui.TextCaption, l.Text(v.notice), view.Colors.SecondaryInk)))
	}
	return layout.Flex{Axis: layout.Vertical, Gap: gtx.Dp(6)}.Layout(gtx, rows...)
}
