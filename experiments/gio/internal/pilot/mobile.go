package pilot

import (
	"errors"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"

	webassets "github.com/waltwang/nestworth-go"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/mobileapi"
)

// MobileAccess owns the same desktop-local HTTP service and mobile asset tree
// as Wails. It never opens another ledger or implements another auth boundary.
type MobileAccess struct {
	*mobileapi.Server
}

var mobileAssetReference = regexp.MustCompile(`(?:src|href)="(/assets/[^" ]+\.(?:js|css))"`)

// NewMobileAccess is available only to a ready, writable desktop session.
// Source-only Go builds may embed the gitkeep instead of built mobile assets:
// in that case do not resume a listener that cannot serve the pairing page.
func NewMobileAccess(service *application.Service, settingsPath string) (*MobileAccess, error) {
	assets, err := fs.Sub(webassets.Dist, "frontend/dist")
	if err != nil {
		return nil, err
	}
	return newMobileAccess(service, settingsPath, assets)
}

func newMobileAccess(service *application.Service, settingsPath string, assets fs.FS) (*MobileAccess, error) {
	if service == nil || assets == nil {
		return nil, errors.New("mobile access requires a ready ledger and built assets")
	}
	page, err := fs.ReadFile(assets, "mobile.html")
	if err != nil || len(page) == 0 {
		return nil, errors.New("mobile frontend assets were not built")
	}
	var script bool
	for _, reference := range mobileAssetReference.FindAllSubmatch(page, -1) {
		name := strings.TrimPrefix(string(reference[1]), "/")
		if !fs.ValidPath(name) {
			return nil, errors.New("mobile frontend references an invalid asset")
		}
		stat, err := fs.Stat(assets, name)
		if err != nil || !stat.Mode().IsRegular() || stat.Size() == 0 {
			return nil, errors.New("mobile frontend assets are incomplete")
		}
		script = script || strings.HasSuffix(name, ".js")
	}
	if !script {
		return nil, errors.New("mobile frontend assets have no script entry point")
	}
	path := filepath.Join(filepath.Dir(settingsPath), "mobile-access.json")
	return &MobileAccess{Server: mobileapi.New(service, path, assets)}, nil
}
