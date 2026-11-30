package desktop

import (
	"context"
	"errors"
	"image"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"github.com/waltwang/nestworth-go/experiments/gio/internal/i18n"
	infra "github.com/waltwang/nestworth-go/internal/infrastructure/continuousbackup"
	"github.com/waltwang/nestworth-go/internal/settings"
	backupapi "github.com/waltwang/nestworth-go/internal/wailsapi/continuousbackup"
	"github.com/waltwang/nestworth-go/internal/wailsapi/recovery"
)

// The real manager stores only isolated synthetic credentials while disabled.
// No remote provider/listing/replication is contacted by this test.
func TestCloudSettingsConfiguredPairCancelFailureRetryAndReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.db")
	m, err := infra.New(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	svc := backupapi.NewService(m, nil, nil, nil)
	h, p := generalSettingsHarness(t)
	p.cloud.service = svc
	h.click("Data", false)
	p.prefs.wait()
	h.frame()
	c := &p.cloud
	if c.current == nil || c.current.view.Enabled || c.current.view.CredentialsConfigured {
		t.Fatalf("initial cloud state %+v", c.current)
	}

	// Enter half of a pair; Save stays unavailable. Even a model-level
	// submission attempt is fenced and must not touch persistent config.
	h.click("R2 account ID", true)
	h.router.Queue(key.EditEvent{Text: strings.Repeat("a", 32)})
	h.frame()
	h.click("Bucket name", true)
	h.router.Queue(key.EditEvent{Text: "synthetic-bucket"})
	h.frame()
	h.click("Access Key ID", true)
	h.router.Queue(key.EditEvent{Text: "synthetic-access"})
	h.frame()
	c.configure(p.prefs, false)
	if c.request != nil || !c.partialPair() || c.access.Editor.Mask == 0 {
		t.Fatal("partial pair posted or exposed")
	}
	before, _ := svc.Status()
	h.click("Cancel", false)
	h.frame()
	after, _ := svc.Status()
	if before != after || c.dirty() {
		t.Fatal("cancel changed persisted config or retained draft")
	}

	// A complete pair with invalid target fails through the shared runtime;
	// the same draft remains editable to fix and retry.
	c.account.Editor.SetText("invalid")
	c.bucket.Editor.SetText("synthetic-bucket")
	c.access.Editor.SetText("synthetic-access")
	c.secret.Editor.SetText("synthetic-secret")
	h.frame()
	h.click("Save backup settings", false)
	p.prefs.wait()
	h.frame()
	if c.problem != i18n.CloudError || c.secret.Text() != "synthetic-secret" {
		t.Fatal("invalid target did not retain retryable draft")
	}
	if v, _ := svc.Status(); v != before {
		t.Fatalf("failed config changed state %+v", v)
	}
	c.account.Editor.SetText(strings.Repeat("a", 32))
	h.frame()
	h.click("Save backup settings", false)
	p.prefs.wait()
	h.frame()
	if c.problem != i18n.NoMessage || c.dirty() || c.access.Text() != "" || c.secret.Text() != "" {
		t.Fatal("success kept secrets or error")
	}
	saved, err := svc.Status()
	if err != nil || !saved.CredentialsConfigured || saved.Enabled || saved.AccountID != strings.Repeat("a", 32) || saved.Bucket != "synthetic-bucket" {
		t.Fatalf("saved redacted config %+v %v", saved, err)
	}
	// Drain outstanding reads before the real manager closes. Opening the
	// same config directory must return redacted persisted status.
	p.prefs.wait()
	c.update()
	if err := m.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	m, err = infra.New(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close(context.Background()) })
	svc = backupapi.NewService(m, nil, nil, nil)
	c.service = svc
	c.nextRead = time.Time{}
	c.refresh(p.prefs)
	p.prefs.wait()
	c.update()
	reopened, err := svc.Status()
	if err != nil || !reopened.CredentialsConfigured || reopened.AccountID != saved.AccountID || reopened.Bucket != saved.Bucket {
		t.Fatalf("reopened %+v %v", reopened, err)
	}
	c.configure(p.prefs, true)
	p.prefs.wait()
	c.update()
	v, err := svc.Status()
	if err != nil || v.CredentialsConfigured || v.Enabled || v.Bucket != saved.Bucket {
		t.Fatalf("removal %+v %v", v, err)
	}
}

type cloudRemoteFixture struct {
	cloudSettingsService
	status      infra.View
	retention   infra.RetentionStatus
	configures  []infra.RetentionUpdate
	executes    []infra.CleanupRequest
	cursors     []string
	inspections []infra.RecoveryPoint
	plan        infra.RetentionPreview
	preview     recovery.RestorePreviewDTO
	pages       map[string]infra.RecoveryPointPage
	failInspect bool
}

func (f *cloudRemoteFixture) Status() (infra.View, error) { return f.status, nil }
func (f *cloudRemoteFixture) RetentionStatus() (infra.RetentionStatus, error) {
	return f.retention, nil
}
func (f *cloudRemoteFixture) ConfigureRetention(u infra.RetentionUpdate) (infra.RetentionStatus, error) {
	f.configures = append(f.configures, u)
	f.retention.Enabled, f.retention.Days = u.Enabled, u.Days
	return f.retention, nil
}
func (f *cloudRemoteFixture) PreviewRetention(context.Context, int) (infra.RetentionPreview, error) {
	return f.plan, nil
}
func (f *cloudRemoteFixture) ExecuteRetention(_ context.Context, u infra.CleanupRequest) (infra.RetentionStatus, error) {
	f.executes = append(f.executes, u)
	f.retention.Result = "completed"
	return f.retention, nil
}
func (f *cloudRemoteFixture) RecoveryPointPage(_ context.Context, cursor string) (infra.RecoveryPointPage, error) {
	f.cursors = append(f.cursors, cursor)
	return f.pages[cursor], nil
}
func (f *cloudRemoteFixture) InspectRestore(_ context.Context, point infra.RecoveryPoint) (recovery.RestorePreviewDTO, error) {
	f.inspections = append(f.inspections, point)
	if f.failInspect {
		return recovery.RestorePreviewDTO{}, errors.New("synthetic provider error should be redacted")
	}
	return f.preview, nil
}

func TestCloudRetentionAndPagedRestoreWorkingDrafts(t *testing.T) {
	p := newTestPreferenceState(t)
	point := infra.RecoveryPoint{StreamID: "test-stream", TXID: "0000000000000001", CapturedAt: "2026-11-29T00:00:00Z"}
	f := &cloudRemoteFixture{
		status: infra.View{CredentialsConfigured: true}, retention: infra.RetentionStatus{Days: 30},
		plan:    infra.RetentionPreview{Token: "test-plan", Ready: true, Items: []infra.RetentionItem{{StreamID: "retained", Eligible: false}, {StreamID: "expired", Eligible: true}}},
		pages:   map[string]infra.RecoveryPointPage{"": {NextCursor: "next"}, "next": {Points: []infra.RecoveryPoint{point}}},
		preview: recovery.RestorePreviewDTO{Token: "test-restore", BackupHousehold: "Synthetic recovery", BackupCurrency: "USD", BackupAccounts: 1},
	}
	var opened []recovery.RestorePreviewDTO
	c := settingsCloud{service: f, openRestore: func(preview recovery.RestorePreviewDTO) { opened = append(opened, preview) }}
	settle := func() { p.wait(); c.update() }
	c.refresh(p)
	settle()
	if c.current == nil {
		t.Fatal("status not loaded")
	}
	c.openRetentionReview(cloudRetentionConfigure, &c.toggleRetention)
	c.confirmRetentionReview(p)
	c.cancelRetentionReview()
	if len(f.configures) != 0 {
		t.Fatal("unacknowledged or canceled retention wrote")
	}
	c.days = 90
	c.openRetentionReview(cloudRetentionConfigure, &c.applyRetention)
	c.ack.Value = true
	c.confirmRetentionReview(p)
	settle()
	if !reflect.DeepEqual(f.configures, []infra.RetentionUpdate{{Enabled: true, Days: 90, Acknowledged: true}}) {
		t.Fatalf("configure %+v", f.configures)
	}
	c.previewCleanup(p)
	settle()
	if !c.retentionReady() {
		t.Fatal("ready backend plan not surfaced")
	}
	c.openRetentionReview(cloudRetentionExecute, &c.clean)
	c.confirmRetentionReview(p)
	c.cancelRetentionReview()
	if len(f.executes) != 0 {
		t.Fatal("unacknowledged/canceled plan executed")
	}
	c.openRetentionReview(cloudRetentionExecute, &c.clean)
	c.ack.Value = true
	c.confirmRetentionReview(p)
	settle()
	if !reflect.DeepEqual(f.executes, []infra.CleanupRequest{{Token: "test-plan", Acknowledged: true}}) || c.plan != nil {
		t.Fatalf("execute %+v", f.executes)
	}
	c.recoveryPage(p, false)
	settle()
	if len(c.points) != 0 || c.nextCursor != "next" {
		t.Fatal("empty page incorrectly treated as end")
	}
	c.recoveryPage(p, true)
	settle()
	if !reflect.DeepEqual(f.cursors, []string{"", "next"}) || len(c.points) != 1 || c.points[0] != point {
		t.Fatalf("pages %+v", c.points)
	}
	f.failInspect = true
	c.inspect(p, point)
	settle()
	if len(opened) != 0 || c.problem != i18n.CloudError {
		t.Fatal("failed download opened restore review")
	}
	f.failInspect = false
	c.inspect(p, point)
	settle()
	if !reflect.DeepEqual(f.inspections, []infra.RecoveryPoint{point, point}) || len(opened) != 1 || opened[0] != f.preview {
		t.Fatalf("restore handoff %+v", opened)
	}
}

func TestCloudRetentionReviewFromDataTab(t *testing.T) {
	h, p := generalSettingsHarness(t)
	h.size = image.Pt(665, 480)
	p.prefs.saved.Appearance = settings.AppearanceDark
	h.frame()
	f := &cloudRemoteFixture{
		status:    infra.View{CredentialsConfigured: true},
		retention: infra.RetentionStatus{Days: 30},
		plan:      infra.RetentionPreview{Token: "test-plan", Ready: true, Items: []infra.RetentionItem{{StreamID: "expired", Eligible: true, Reason: "expired-sealed"}}},
	}
	p.cloud.service = f
	h.click("Data", false)
	p.prefs.wait()
	h.frame()
	c := &p.cloud
	h.click("Enable history cleanup", false)
	h.frame()
	if !c.reviewOpen() || !p.blocking() {
		t.Fatal("retention enable did not open blocking review")
	}
	h.click("Cancel", false)
	h.frame()
	if c.reviewOpen() || len(f.configures) != 0 {
		t.Fatal("modal cancel configured retention")
	}
	h.focused(&c.toggleRetention)
	h.click("Enable history cleanup", false)
	h.frame()
	h.click("I understand older backup history will be permanently deleted.", false)
	h.frame()
	h.click("Enable cleanup", false)
	p.prefs.wait()
	h.frame()
	if !f.retention.Enabled || len(f.configures) != 1 || !f.configures[0].Acknowledged {
		t.Fatalf("confirmed enable %+v", f.configures)
	}
	h.click("Preview cleanup", false)
	p.prefs.wait()
	h.frame()
	h.click("Clean up now", false)
	h.frame()
	if !c.reviewOpen() {
		t.Fatal("cleanup did not open review")
	}
	h.click("Cancel", false)
	h.frame()
	if len(f.executes) != 0 {
		t.Fatal("cancel ran cleanup")
	}
	h.click("Clean up now", false)
	h.frame()
	h.click("I understand older backup history will be permanently deleted.", false)
	h.frame()
	h.click("Permanently delete eligible history", false)
	p.prefs.wait()
	h.frame()
	if len(f.executes) != 1 || f.executes[0].Token != "test-plan" || !f.executes[0].Acknowledged {
		t.Fatalf("cleanup %+v", f.executes)
	}
}
