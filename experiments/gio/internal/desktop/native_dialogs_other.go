//go:build !darwin || ios || !cgo

package desktop

// macOS is the supported native target for this parity pass. Fail closed on
// unsupported platforms; a missing picker must not masquerade as cancellation.
func promptNativeDialog(desktopDialogRequest) (desktopDialogResult, error) {
	return desktopDialogResult{}, errNativeDialogUnavailable
}
