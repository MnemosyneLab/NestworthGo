package pilot

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	webassets "github.com/waltwang/nestworth-go"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/jsoncodec"
	"github.com/waltwang/nestworth-go/internal/mobileapi"
	"github.com/waltwang/nestworth-go/internal/testfixture"
)

var syntheticMobileAssets = fstest.MapFS{
	"mobile.html":           {Data: []byte(`<html><script src="/assets/mobile-test.js"></script></html>`)},
	"assets/mobile-test.js": {Data: []byte("// synthetic mobile script")},
}

func openMobileFixture(t *testing.T, paths Paths) (*Session, *application.Service) {
	t.Helper()
	session, err := OpenSession(t.Context(), paths)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	service := testfixture.NewService(testfixture.Repository(session.DB))
	service.SetLiveDatabasePath(paths.DatabasePath())
	return session, service
}

func reserveMobileLoopback(t *testing.T) net.Listener {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return l
}

func mobileRequest(t *testing.T, address, method, route string, body any, bearer, csrf string) (int, []byte) {
	t.Helper()
	var raw []byte
	if body != nil {
		var err error
		raw, err = jsoncodec.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	request, err := http.NewRequest(method, address+route, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Origin", address)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Nestworth-Mobile", "1")
	if bearer != "" {
		request.Header.Set("Authorization", "Bearer "+bearer)
		request.Header.Set("X-CSRF-Token", csrf)
	}
	client := &http.Client{Timeout: 3 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, err = io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, raw
}

func TestMobileAccessAssetsFailClosed(t *testing.T) {
	_, paths := testPaths(t)
	if err := seedTestLedger(t.Context(), paths); err != nil {
		t.Fatal(err)
	}
	_, app := openMobileFixture(t, paths)
	for _, assets := range []fs.FS{nil, fstest.MapFS{}, fstest.MapFS{
		"mobile.html": {Data: []byte(`<html></html>`)},
	}, fstest.MapFS{
		"mobile.html": {Data: []byte(`<html><script src="/assets/missing.js"></script></html>`)},
	}} {
		if owner, err := newMobileAccess(app, paths.SettingsPath(), assets); owner != nil || err == nil {
			t.Fatal("accepted missing mobile frontend assets")
		}
	}
	if owner, err := newMobileAccess(nil, paths.SettingsPath(), syntheticMobileAssets); owner != nil || err == nil {
		t.Fatal("accepted mobile access for a blocked startup")
	}
}

func TestMobileAccessProfileLifecycle(t *testing.T) {
	_, paths := testPaths(t)
	if err := seedTestLedger(t.Context(), paths); err != nil {
		t.Fatal(err)
	}
	session, app := openMobileFixture(t, paths)
	owner, err := newMobileAccess(app, paths.SettingsPath(), syntheticMobileAssets)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = owner.Close() })
	if owner.Status().Running || owner.Status().Config.Enabled {
		t.Fatal("mobile access enabled by default")
	}
	configPath := filepath.Join(filepath.Dir(paths.SettingsPath()), "mobile-access.json")
	token, err := owner.GenerateToken()
	if err != nil || len(token) != 10 {
		t.Fatal("could not generate a connection draft")
	}
	if _, err := os.Stat(configPath); !os.IsNotExist(err) {
		t.Fatal("generating a draft wrote the stored configuration")
	}
	listener := reserveMobileLoopback(t)
	config := mobileapi.Config{Enabled: true, Listen: listener.Addr().String(), Token: token}
	if status, err := owner.Configure(config); err == nil || status.Running || status.Error != "port_in_use" {
		t.Fatal("occupied private port did not produce a stopped/retry state")
	}
	if _, err := os.Stat(configPath); !os.IsNotExist(err) {
		t.Fatal("failed first apply persisted configuration")
	}
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	status, err := owner.Configure(config)
	if err != nil || !status.Running || status.Config != config || strings.Contains(status.URL, token) {
		t.Fatal("retry did not start a pairing URL without a token")
	}
	info, err := os.Stat(configPath)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("stored token is not in the private settings file")
	}
	address := status.URL
	code, body := mobileRequest(t, address, http.MethodGet, "/", nil, "", "")
	if code != 200 || !bytes.Equal(body, syntheticMobileAssets["mobile.html"].Data) {
		t.Fatal("did not serve the mobile page")
	}
	code, body = mobileRequest(t, address, http.MethodGet, "/assets/mobile-test.js", nil, "", "")
	if code != 200 || !bytes.Equal(body, syntheticMobileAssets["assets/mobile-test.js"].Data) {
		t.Fatal("did not serve the mobile script")
	}
	code, _ = mobileRequest(t, address, http.MethodGet, "/mobile-api/v1/bootstrap", nil, "", "")
	if code != 401 {
		t.Fatal("unauthenticated request exposed household read")
	}
	code, body = mobileRequest(t, address, http.MethodPost, "/mobile-api/v1/session", map[string]any{"token": token, "remember": true}, "", "")
	var login struct {
		AccessToken string `json:"accessToken"`
		CSRFToken   string `json:"csrfToken"`
		Device      struct {
			Permissions mobileapi.Permissions `json:"permissions"`
		} `json:"device"`
	}
	if err := jsoncodec.Unmarshal(body, &login); err != nil || code != 200 || login.AccessToken == "" || login.CSRFToken == "" || bytes.Contains(body, []byte(token)) ||
		login.Device.Permissions != (mobileapi.Permissions{Read: true, Record: true, Market: true, Manual: true}) {
		t.Fatal("pairing did not return the supported mobile grant and separate session")
	}
	code, body = mobileRequest(t, address, http.MethodGet, "/mobile-api/v1/bootstrap", nil, login.AccessToken, login.CSRFToken)
	if code != 200 || !bytes.Contains(body, []byte("Harbor Sample Household")) {
		t.Fatal("paired client did not reach the synthetic household")
	}
	if err := owner.Close(); err != nil || owner.Status().Running {
		t.Fatal("normal desktop close did not stop the listener")
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	_, reopenedService := openMobileFixture(t, paths)
	reopened, err := newMobileAccess(reopenedService, paths.SettingsPath(), syntheticMobileAssets)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	if reopened.Status().Config != config || reopened.Status().Running || reopened.Resume() != nil || !reopened.Status().Running {
		t.Fatal("reopen did not restore saved enabled connection")
	}
	code, body = mobileRequest(t, address, http.MethodGet, "/mobile-api/v1/session", nil, login.AccessToken, login.CSRFToken)
	var fresh struct {
		CSRFToken string `json:"csrfToken"`
	}
	if err := jsoncodec.Unmarshal(body, &fresh); err != nil || code != 200 || fresh.CSRFToken == "" || fresh.CSRFToken == login.CSRFToken {
		t.Fatal("remembered login was not restored with fresh process CSRF")
	}
	if err := reopened.RevokeForRestore(); err != nil || reopened.Status().Running {
		t.Fatal("restore fence did not stop and revoke mobile access")
	}
	if err := reopened.Resume(); err != nil {
		t.Fatal(err)
	}
	code, _ = mobileRequest(t, address, http.MethodGet, "/mobile-api/v1/session", nil, login.AccessToken, fresh.CSRFToken)
	if code != 401 {
		t.Fatal("restore fence retained a previously paired session")
	}
	config.Enabled = false
	if status, err := reopened.Configure(config); err != nil || status.Running {
		t.Fatal("disabling mobile access did not stop the listener")
	}
	if err := reopened.Close(); err != nil {
		t.Fatal(err)
	}
	final, err := newMobileAccess(reopenedService, paths.SettingsPath(), syntheticMobileAssets)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = final.Close() })
	if final.Status().Config != config || final.Resume() != nil || final.Status().Running {
		t.Fatal("disabled connection unexpectedly resumed")
	}
}

// The regular source-only Linux Go job may have only the committed gitkeep.
// A preview package builds frontend/dist first; exercise those actual bytes
// when present, and separately test the fail-closed source-only path above.
func TestMobileAccessEmbeddedFrontend(t *testing.T) {
	if _, err := webassets.Dist.ReadFile("frontend/dist/mobile.html"); errors.Is(err, fs.ErrNotExist) {
		t.Skip("frontend/dist mobile bundle not built")
	}
	_, paths := testPaths(t)
	if err := seedTestLedger(t.Context(), paths); err != nil {
		t.Fatal(err)
	}
	_, app := openMobileFixture(t, paths)
	owner, err := NewMobileAccess(app, paths.SettingsPath())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = owner.Close() })
	l := reserveMobileLoopback(t)
	addr := l.Addr().String()
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	status, err := owner.Configure(mobileapi.Config{Enabled: true, Listen: addr, Token: "SYNTHETIC1"})
	if err != nil {
		t.Fatal(err)
	}
	code, body := mobileRequest(t, status.URL, http.MethodGet, "/", nil, "", "")
	if code != 200 {
		t.Fatal("embedded frontend is not served by the Gio mobile listener")
	}
	for _, ref := range mobileAssetReference.FindAllSubmatch(body, -1) {
		code, served := mobileRequest(t, status.URL, http.MethodGet, string(ref[1]), nil, "", "")
		expected, err := webassets.Dist.ReadFile("frontend/dist" + string(ref[1]))
		if err != nil || code != 200 || !bytes.Equal(served, expected) {
			t.Fatalf("embedded asset %s is not served intact", ref[1])
		}
	}
}
