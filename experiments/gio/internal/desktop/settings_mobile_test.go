package desktop

import (
	"bytes"
	"image"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"gioui.org/io/key"
	"github.com/google/uuid"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/pilot"
	"github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/jsoncodec"
	"github.com/waltwang/nestworth-go/internal/mobileapi"
	"github.com/waltwang/nestworth-go/internal/settings"
)

func settingsMobileRequest(t *testing.T, url, route, method string, in any, bearer, csrf string) (int, []byte) {
	t.Helper()
	var data []byte
	if in != nil {
		var err error
		data, err = jsoncodec.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
	}
	request, err := http.NewRequest(method, url+"/mobile-api/v1"+route, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Origin", url)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Nestworth-Mobile", "1")
	if bearer != "" {
		request.Header.Set("Authorization", "Bearer "+bearer)
		request.Header.Set("X-CSRF-Token", csrf)
	}
	response, err := (&http.Client{Timeout: 3 * time.Second}).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, err = io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, data
}

// Exercise the Gio Settings tab with the same runtime used by Wails. The
// browser-side HTTP operation uses the existing mobile preview/confirmation
// contract and the same application service as all desktop pages.
func TestSettingsMobileAccessDraftRetryAndExternalRecordRefresh(t *testing.T) {
	ctx := t.Context()
	app, storage, paths, bank := seedBankBalanceFixture(t, true)
	app.SetLiveDatabasePath(paths.DatabasePath())
	configPath := filepath.Join(filepath.Dir(paths.SettingsPath()), "mobile-access.json")
	server := mobileapi.New(app, configPath, fstest.MapFS{"mobile.html": {Data: []byte("synthetic mobile entry")}})
	t.Cleanup(func() { _ = server.Close() })
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	address := listener.Addr().String()
	clock := func() time.Time { return accountTestClock }
	// An optional trend can materialize ordinary derived snapshots. Focus this
	// check on the authoritative live valuation and Ledger facts.
	overview := newOverviewPage(ctx, overviewReaderFunc(app.Overview), clock, func() {})
	accounts := newAccountsPage(ctx, app, clock, func() {})
	timeline := newLedgerHistory(ctx, app, clock, func() {})
	prefs := newTestPreferenceState(t)
	prefs.saved.Language = settings.LanguageEnglish
	h := newShellHarnessWithPages(t, ledgerPages{prefs: prefs, overview: overview, accounts: accounts, history: timeline, version: app.MobileDataVersion})
	h.size = image.Pt(1120, 960)
	p := h.shell.settingsPage
	p.mobile.service = server
	wake := make(chan struct{}, 1)
	detach := attachExternalIntegrations(h.shell, Integrations{Mobile: &pilot.MobileAccess{Server: server}}, func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	})
	t.Cleanup(detach)
	m := &p.mobile
	settle := func() {
		for range 3 {
			h.frame()
			prefs.wait()
			overview.workers.Wait()
			accounts.workers.Wait()
			timeline.model.Wait()
			timeline.reads.workers.Wait()
		}
		h.frame()
	}
	click := func(label string) { t.Helper(); h.click(label, false); settle() }
	settle()
	if overview.current == nil || overview.current.value.NetWorth.String() != "70" {
		t.Fatal("initial Overview is not the isolated synthetic balance")
	}
	click("Settings")
	click(i18n.English.Text(i18n.SettingsMobileTab))
	if !m.loaded || server.Status().Running || m.enabled.Value {
		t.Fatal("mobile panel did not load the disabled default")
	}
	h.router.Source().Execute(key.FocusCmd{Tag: &p.tabs[settingsMobileAccess]})
	h.frame()
	h.press(key.NameTab)
	h.focused(&m.enabled)
	h.router.Queue(key.Event{Name: key.NameTab, Modifiers: key.ModShift, State: key.Press})
	h.frame()
	h.focused(&p.tabs[settingsMobileAccess])
	h.router.Queue(key.Event{Name: key.NameTab, Modifiers: key.ModShift, State: key.Release})
	h.frame()
	click("Enable mobile access")
	setBankField(h, "LAN listen address", &m.listen, address)
	click("Generate token")
	if len(m.token.Text()) != 10 || !m.visible || m.token.Editor.Mask != 0 {
		t.Fatal("generated mobile token was not a revealed, unsubmitted draft")
	}
	click("Discard connection draft")
	if m.config() != (mobileapi.Config{}) || m.visible || m.token.Editor.Mask == 0 || server.Status().Running {
		t.Fatal("discard changed the running server or retained a revealed token")
	}
	if _, err := os.Stat(configPath); !os.IsNotExist(err) {
		t.Fatal("discarded mobile draft wrote a configuration")
	}
	click("Enable mobile access")
	setBankField(h, "LAN listen address", &m.listen, address)
	setBankField(h, "Mobile token", &m.token, "short")
	click("Apply connection settings")
	if m.problem != i18n.MobileInvalidToken || server.Status().Running || m.token.Text() != "short" {
		t.Fatal("failed validation did not keep the draft")
	}
	const token = "SYNTHETIC1"
	setBankField(h, "Mobile token", &m.token, token)
	click("Apply connection settings")
	if m.status.Error != "port_in_use" || m.status.Running || m.token.Text() != token {
		t.Fatalf("bind failure did not expose retryable state: status=%q running=%v problem=%d token-matches=%v enabled=%v listen-matches=%v", m.status.Error, m.status.Running, m.problem, m.token.Text() == token, m.enabled.Value, m.listen.Text() == address)
	}
	if _, err := os.Stat(configPath); !os.IsNotExist(err) {
		t.Fatal("a rejected apply persisted a token")
	}
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	click("Apply connection settings")
	if !m.status.Running || m.notice != i18n.MobileSaved || m.visible || m.token.Editor.Mask == 0 || strings.Contains(m.status.URL, token) || len(m.qr) == 0 {
		t.Fatal("successful apply did not mask token and present an address-only pairing QR")
	}
	if !reflect.DeepEqual(m.qr, mobileAddressQR(m.status.URL)) {
		t.Fatal("QR differs from the address-only encoder")
	}
	click("Show token")
	if !m.visible {
		t.Fatal("token reveal action did not work")
	}
	click("Market data")
	if m.visible || m.token.Editor.Mask == 0 {
		t.Fatal("leaving Mobile retained a revealed secret")
	}
	click(i18n.English.Text(i18n.SettingsMobileTab))
	if m.visible || m.token.Text() != token || !m.status.Running {
		t.Fatal("returning to Mobile lost saved status or restored token visibility")
	}
	// At the compact width, a dark appearance must keep all controls reachable
	// and the QR still encodes the same address rather than the theme colors.
	h.size = image.Pt(665, 480)
	prefs.saved.Appearance = settings.AppearanceDark
	settle()
	if h.revealed("Apply connection settings", false).Empty() || h.revealed("Copy address", false).Empty() {
		t.Fatal("mobile connection controls are unreachable at compact width")
	}
	h.size = image.Pt(1120, 960)
	settle()
	click("Overview")
	url := m.status.URL
	code, data := settingsMobileRequest(t, url, "/session", http.MethodPost, map[string]string{"token": token}, "", "")
	var grant struct {
		Token string `json:"accessToken"`
		CSRF  string `json:"csrfToken"`
	}
	if err := jsoncodec.Unmarshal(data, &grant); err != nil || code != 200 || grant.Token == "" || grant.CSRF == "" {
		t.Fatal("could not pair with the settings listener")
	}
	before := app.MobileDataVersion()
	operation := uuid.NewString()
	code, data = settingsMobileRequest(t, url, "/record-previews", http.MethodPost, application.MobileRecordInput{OperationID: operation, Kind: "income", AccountID: bank.String(), Amount: "7.125", Currency: "USD", Note: "Synthetic mobile receipt"}, grant.Token, grant.CSRF)
	var preview struct {
		Plan string `json:"planId"`
	}
	if err := jsoncodec.Unmarshal(data, &preview); err != nil || code != 200 || preview.Plan == "" || app.MobileDataVersion() != before {
		t.Fatal("mobile review wrote authoritative facts")
	}
	settle()
	if overview.current.value.NetWorth.String() != "70" {
		t.Fatal("unconfirmed preview changed Overview")
	}
	confirm := map[string]string{"planId": preview.Plan, "operationId": operation}
	code, _ = settingsMobileRequest(t, url, "/record-confirmations", http.MethodPost, confirm, grant.Token, "wrong-csrf")
	if code != 403 || app.MobileDataVersion() != before {
		t.Fatal("denied mobile confirmation changed the ledger")
	}
	click("Ledger activity")
	for range 2 {
		code, data = settingsMobileRequest(t, url, "/record-confirmations", http.MethodPost, confirm, grant.Token, grant.CSRF)
		if code != 200 || !bytes.Contains(data, []byte("committed")) {
			t.Fatal("mobile confirmation/retry did not read the durable receipt")
		}
	}
	select {
	case <-wake:
	default:
		t.Fatal("the mobile commit did not request a frame on the open ledger")
	}
	settle()
	if h.shell.externalMobile == nil || h.shell.seenExternalMobile == 0 || h.shell.seenExternalMobile != h.shell.externalMobile.data.Load() {
		t.Fatal("the desktop frame did not consume the mobile write notification")
	}
	if len(timeline.model.Rows()) == 0 || timeline.model.Rows()[0].Note == nil || *timeline.model.Rows()[0].Note != "Synthetic mobile receipt" {
		t.Fatal("the open Ledger did not display the external receipt")
	}
	click("Overview")
	if overview.current == nil || overview.current.value.NetWorth.String() != "77.125" {
		t.Fatal("Overview did not reread the mobile committed value")
	}
	click("Accounts")
	var pageBalance string
	if accounts.current != nil {
		for _, row := range accounts.current.rows {
			if row.record.Account.ID == bank && row.record.LatestValue != nil {
				pageBalance = row.record.LatestValue.Amount.CanonicalAmount()
			}
		}
	}
	if pageBalance != "107.125" {
		t.Fatal("Accounts page did not read back the external change")
	}
	if record := readBankRecord(t, app, bank); record.LatestValue.Amount.CanonicalAmount() != "107.125" {
		t.Fatal("account balance did not match the one intended mobile change")
	}
	click("Ledger activity")
	if len(timeline.model.Rows()) == 0 || timeline.model.Rows()[0].Note == nil || *timeline.model.Rows()[0].Note != "Synthetic mobile receipt" {
		t.Fatal("Ledger did not display the external receipt")
	}
	if err := server.Close(); err != nil {
		t.Fatal(err)
	}
	if err := storage.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, _ := reopenBaselineProfile(t, paths)
	if record := readBankRecord(t, reopened, bank); record.LatestValue.Amount.CanonicalAmount() != "107.125" {
		t.Fatal("mobile receipt did not survive reopen exactly once")
	}
}
