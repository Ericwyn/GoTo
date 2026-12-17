package desktop

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/core"
)

func openCURLDraftForTest(t *testing.T, a *App, command string) *Tab {
	t.Helper()
	a.OpenImportCURLModal()
	a.Interop().CURLInput = command
	a.OpenCURLDraft()
	if a.Interop().ImportErr != "" {
		t.Fatal(a.Interop().ImportErr)
	}
	tab := a.ps.activeTab()
	if tab == nil || !tab.Unsaved || !tab.Dirty {
		t.Fatalf("draft not opened: %+v", tab)
	}
	return tab
}

func TestCURLDraftNoProxyExportReimportAndSend(t *testing.T) {
	a, ps := openTestProject(t, "cURL round trip")
	setInteropTestLanguage(t, a, langSimplifiedChinese)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || r.Method != "POST" || r.URL.Path != "/items" || r.URL.Query().Get("token") != "demo+value" ||
			r.Header.Get("Content-Type") != "application/json" || string(body) != `{"limit":5,"pid":123}` {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	cmd := fmt.Sprintf(`curl -sS --max-time 10 --noproxy '*' \
  '%s/items?token=demo%%2Bvalue' \
  -H 'Content-Type: application/json' \
  --data '{"pid":123,"limit":5}'`, server.URL)
	// Send the original draft, then each exported file after reimporting
	// it. Never execute clipboard commands, even in this loopback test.
	shells := []core.CURLShell{core.CURLPOSIX, core.CURLCMD, core.CURLPowerShell}
	for pass := 0; pass <= len(shells); pass++ {
		tab := openCURLDraftForTest(t, a, cmd)
		if tab.URL != server.URL+"/items" || tab.Method != "POST" || tab.Timeout != "10s" || len(a.undefinedFor(tab)) != 0 {
			t.Fatalf("pass %d: incorrect draft %s %s timeout=%s", pass, tab.Method, tab.URL, tab.Timeout)
		}
		if pass == 0 && (len(tab.ImportNotes) != 1 || !strings.Contains(a.displayLossLine(tab.ImportNotes[0]), "代理设置")) {
			t.Fatalf("missing proxy setting note: %+v", tab.ImportNotes)
		}
		req, plan, red, err := a.buildTrackedTabPlan(t.Context(), tab)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := a.executeTabPlan(t.Context(), tab, req, plan, red)
		if err != nil || resp.Status != http.StatusNoContent {
			t.Fatalf("pass %d: HTTP response %+v / %v", pass, resp, err)
		}
		if pass == len(shells) {
			break
		}
		st := a.Interop()
		st.ExportCURLShell = int(shells[pass])
		st.ExportOutputPath, st.ExportOverwrite = "previous-export.zip", true
		a.OpenExportCURLForActiveRequest()
		if st.ExportErr != "" || st.ExportOutputPath != "" || st.ExportOverwrite || !strings.Contains(st.ExportPreviewText, "demo%2Bvalue") {
			t.Fatalf("unexpected export or stale file destination: %s", st.ExportErr)
		}
		st.ExportOutputPath = filepath.Join(t.TempDir(), "request.curl")
		a.ExecuteExportToFile()
		data, err := os.ReadFile(st.ExportOutputPath)
		if err != nil || string(data) != st.ExportPreviewText+"\n" {
			t.Fatalf("file differs from preview: %v / %s", err, st.ExportErr)
		}
		if fi, err := os.Stat(st.ExportOutputPath); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) {
			t.Fatalf("export file must be private: %v / %v", fi, err)
		}
		cmd = string(data)
		st.ExportCURLRedact = true
		a.RefreshExportPreview()
		if st.ExportErr != "" || strings.Contains(st.ExportPreviewText, "demo") {
			t.Fatalf("redacted query export: %s / %s", st.ExportErr, st.ExportPreviewText)
		}
		st.ExportOpen = false
	}
	if len(ps.project.Requests) != 0 || len(ps.tabs) != len(shells)+1 {
		t.Fatal("round trip must not create a project request or reuse the old draft")
	}
}

func TestCURLDraftDebugThenSaveWithoutEarlyWrites(t *testing.T) {
	a, ps := openTestProject(t, "cURL debug first")
	before, _, _ := ps.project.Store.Read("environments/dev.yaml")
	var received bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received = r.Method == "POST" && r.URL.Query().Get("page") == "3" && r.Header.Get("Authorization") == "Bearer local-token" && r.Header.Get("Cookie") == "sid=local-cookie"
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"ok":true}`)
	}))
	defer server.Close()
	tab := openCURLDraftForTest(t, a, fmt.Sprintf(`curl '%s?page=3' -H 'Authorization: Bearer local-token' -H 'Cookie: sid=local-cookie' -H 'Content-Type: application/json' -d '{"amount":99}'`, server.URL))
	if len(ps.project.Requests) != 0 || tab.Entry.RelPath != "" {
		t.Fatal("draft wrote request")
	}
	if saved, _ := a.AutoSaveTick(); saved != 0 {
		t.Fatal("auto-save persisted draft")
	}
	if _, err := a.SyncNow(); err != nil {
		t.Fatal(err)
	}
	if a.ConflictForTab(tab) != nil {
		t.Fatal("draft treated as deleted file")
	}
	_, plan, red, err := a.buildTrackedTabPlan(context.Background(), tab)
	if err != nil {
		t.Fatal(err)
	}
	res, err := a.executeTabPlan(context.Background(), tab, tab.Entry.Request, plan, red)
	if err != nil || !received || res.Status != 200 {
		t.Fatalf("debug send failed: %v received=%v res=%+v", err, received, res)
	}
	tab.Resp = res
	a.OpenExportCURLForActiveRequest()
	if a.Interop().ExportErr != "" || !strings.Contains(a.Interop().ExportPreviewText, server.URL) {
		t.Fatalf("draft export: %s", a.Interop().ExportErr)
	}
	if !strings.Contains(a.Interop().ExportPreviewText, "local-token") {
		t.Fatal("default cURL export should resolve draft credentials")
	}
	a.Interop().ExportCURLRedact = true
	a.RefreshExportPreview()
	if strings.Contains(a.Interop().ExportPreviewText, "local-token") {
		t.Fatal("redacted cURL export leaked credentials")
	}
	a.saveActiveWithFeedback()
	if a.saveAs == nil || !a.saveAs.open || len(ps.project.Requests) != 0 {
		t.Fatal("first Save must ask for name/folder before persisting")
	}
	a.saveAs.name = "Debugged request"
	a.submitRequestSaveAs()
	if a.saveAs.open || tab.Unsaved || tab.Dirty || ps.activeTab() != tab || tab.Resp != res {
		t.Fatal("save did not promote existing tab preserving response")
	}
	data, _, err := ps.project.Store.Read(tab.Entry.RelPath)
	if err != nil || !strings.Contains(string(data), server.URL) || strings.Contains(string(data), "local-token") || strings.Contains(string(data), "local-cookie") {
		t.Fatalf("incorrect/sensitive saved content: %v", err)
	}
	after, _, _ := ps.project.Store.Read("environments/dev.yaml")
	if string(before) != string(after) {
		t.Fatal("import changed environment")
	}
	tab.URL = server.URL + "/edited"
	tab.Dirty = true
	if err := a.saveTabSynced(tab); err != nil {
		t.Fatal(err)
	}
	if len(ps.project.Requests) != 1 {
		t.Fatal("subsequent save duplicated request")
	}
}

func TestCURLDraftIndependentTabsAndCredentials(t *testing.T) {
	a, ps := openTestProject(t, "cURL isolated drafts")
	first := openCURLDraftForTest(t, a, `curl https://example.com -H 'Authorization: Bearer first-token'`)
	second := openCURLDraftForTest(t, a, `curl https://example.com -H 'Authorization: Bearer second-token'`)
	if len(ps.tabs) != 2 || first == second || tabIdentity(first) == tabIdentity(second) || len(ps.project.Requests) != 0 {
		t.Fatal("imports must open independent unsaved tabs")
	}
	for _, tc := range []struct {
		tab   *Tab
		token string
	}{{first, "first-token"}, {second, "second-token"}} {
		_, plan, _, err := a.buildTrackedTabPlan(context.Background(), tc.tab)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, h := range plan.Headers {
			if h[0] == "Authorization" && h[1] == "Bearer "+tc.token {
				found = true
			}
		}
		if !found {
			t.Fatal("cross-tab credentials or missing token")
		}
	}
	a.startClose(ps, []*Tab{second})
	a.resolveCloseDirty(false)
	if ps.indexOfTab(second) >= 0 || len(ps.project.Requests) != 0 {
		t.Fatal("discard must not write request")
	}
}

func TestCURLDraftSessionRestore(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "config.json")
	dir := writeProject(t, "cURL session")
	mgr := sessionManager(t, cfg)
	if err := mgr.openProject(dir); err != nil {
		t.Fatal(err)
	}
	a := mgr.workspaces[0]
	tab := openCURLDraftForTest(t, a, `curl https://example.com/draft -H 'Authorization: Bearer session-token'`)
	id := tab.Entry.Request.ID
	a.saveSession()
	info, err := os.Stat(a.sessionPath())
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("session permissions: %v %v", info, err)
	}
	mgr2 := sessionManager(t, cfg)
	if err := mgr2.openProject(dir); err != nil {
		t.Fatal(err)
	}
	restored := mgr2.workspaces[0]
	got := restored.ps.activeTab()
	if got == nil || !got.Unsaved || !got.Dirty || got.Entry.Request.ID != id || len(restored.ps.project.Requests) != 0 {
		t.Fatalf("draft restore: %+v", got)
	}
	_, plan, _, err := restored.buildTrackedTabPlan(context.Background(), got)
	if err != nil || plan == nil {
		t.Fatalf("restored draft cannot send: %v", err)
	}
	// A new draft after restart cannot collide with a restored one.
	another := openCURLDraftForTest(t, restored, `curl https://example.com/draft`)
	if another.Entry.Request.ID == id {
		t.Fatal("restored/new draft identity collision")
	}
}

func TestCURLDraftRejectsInvalidAndShellCommands(t *testing.T) {
	a, ps := openTestProject(t, "invalid cURL")
	for _, command := range []string{"", "not curl", "curl https://example.com; touch /tmp/never-execute", "curl $(whoami)"} {
		a.OpenImportCURLModal()
		a.Interop().CURLInput = command
		a.OpenCURLDraft()
		if a.Interop().ImportErr == "" || len(ps.tabs) != 0 || len(ps.project.Requests) != 0 {
			t.Fatalf("unsafe/invalid command opened: %q", command)
		}
	}
}

func TestCURLDraftPreviews(t *testing.T) {
	out := os.Getenv("PREVIEW_OUT")
	if out == "" {
		t.Skip("set PREVIEW_OUT for native renders")
	}
	for _, dark := range []bool{false, true} {
		a, _ := openTestProject(t, "cURL import")
		a.mgr.cfg.cfg.Language = string(langSimplifiedChinese)
		if dark {
			a.mgr.cfg.cfg.Appearance = "Dark"
		}
		a.OpenImportCURLModal()
		a.Interop().CURLInput = `curl 'https://api.example.com/users?page=1' -H 'Content-Type: application/json' -d '{"name":"Demo"}' -k`
		tt := ui.NewTester(a.View, 1290, 780)
		tt.Advance(time.Second)
		writeRGBA(t, tt.Image(), out, fmt.Sprintf("curl-import-dark%v.png", dark))
		if err := tt.Click(a.interopMsg().CURLDraftOpen); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		writeRGBA(t, tt.Image(), out, fmt.Sprintf("curl-draft-dark%v.png", dark))
	}
}

func TestCURLDraftRenameAndFirstSave(t *testing.T) {
	a, ps := openTestProject(t, "Rename cURL draft")
	tab := openCURLDraftForTest(t, a, `curl https://example.com`)
	tab.renaming = true
	tab.renameText = "Draft renamed"
	if err := ps.commitTabRename(tab); err != nil {
		t.Fatal(err)
	}
	if tab.Title != "Draft renamed" || len(ps.project.Requests) != 0 {
		t.Fatal("rename must remain memory-only")
	}
	if err := a.saveTabSynced(tab); err != nil {
		t.Fatal(err)
	}
	if tab.Unsaved || tab.Dirty || len(ps.project.Requests) != 1 {
		t.Fatal("explicit save must persist once")
	}
}

func TestCURLDraftSendButtonPath(t *testing.T) {
	a, ps := openTestProject(t, "cURL send button")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer send-token" {
			w.WriteHeader(401)
			return
		}
		fmt.Fprint(w, `{"ok":true}`)
	}))
	defer server.Close()
	tab := openCURLDraftForTest(t, a, fmt.Sprintf(`curl '%s' -H 'Authorization: Bearer send-token'`, server.URL))
	window := &queuedWindow{fakeWindow: &fakeWindow{}, updates: make(chan func(), 32)}
	a.win = window
	a.trySend(tab)
	if a.sendGuard != nil {
		t.Fatal("imported credentials incorrectly treated as missing")
	}
	waitForSendDone(t, window, tab)
	if tab.Resp == nil || tab.Resp.Status != 200 || !tab.Unsaved || len(ps.project.Requests) != 0 {
		t.Fatalf("unsaved send failed: status=%s response=%+v", a.status, tab.Resp)
	}
}
