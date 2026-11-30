package pilot

import (
	"errors"
	"net/url"
	"os/exec"
	"runtime"
)

// Open only an explicit, ordinary HTTP(S) URL supplied by a product action.
// No shell expansion, file schemes or credential-bearing URLs.
func OpenNativeURL(raw string) error {
	u, err := nativeBrowserURL(raw)
	if err != nil {
		return err
	}
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", u.String()).Run()
	case "linux":
		return exec.Command("xdg-open", u.String()).Run()
	default:
		return errors.New("browser opener unavailable")
	}
}

func nativeBrowserURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.Opaque != "" {
		return nil, errors.New("invalid browser URL")
	}
	return u, nil
}
