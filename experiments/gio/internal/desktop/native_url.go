package desktop

import "github.com/waltwang/nestworth-go/experiments/gio/internal/pilot"

func openNativeURL(raw string) error { return pilot.OpenNativeURL(raw) }
