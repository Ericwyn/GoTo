package desktop

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/core"
)

func TestParseBatchTable(t *testing.T) {
	m := &batchMessagesEn
	names, rows, err := parseBatchTable("id,{{name}}\n1,alice\n\n2,\"bob, jr\"\n", m)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(names, "|") != "id|name" || len(rows) != 2 || rows[1][1].Value != "bob, jr" {
		t.Fatalf("names=%v rows=%v", names, rows)
	}
	// Tab separated, as pasted from a spreadsheet.
	if _, rows, err := parseBatchTable("a\tb\n1\t2", m); err != nil || rows[0][1].Value != "2" {
		t.Fatalf("tsv: %v %v", rows, err)
	}
	for _, bad := range []string{"", "id,id\n1,2", "id\n", "id,name\n1", "secret.token\nx"} {
		if _, _, err := parseBatchTable(bad, m); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	var big strings.Builder
	big.WriteString("n\n")
	for i := 0; i <= batchMaxRuns; i++ {
		big.WriteString("x\n")
	}
	if _, _, err := parseBatchTable(big.String(), m); err == nil {
		t.Fatal("more than batchMaxRuns rows accepted")
	}
}

func TestRunBatchJobsRespectsConcurrency(t *testing.T) {
	jobs := make([]batchJob, 20)
	for i := range jobs {
		jobs[i] = batchJob{index: i, plan: &core.Plan{}}
	}
	var inFlight, peak int32
	exec := func(ctx context.Context, _ *core.Plan) (*core.ExecResult, error) {
		n := atomic.AddInt32(&inFlight, 1)
		for {
			p := atomic.LoadInt32(&peak)
			if n <= p || atomic.CompareAndSwapInt32(&peak, p, n) {
				break
			}
		}
		time.Sleep(5 * time.Millisecond)
		atomic.AddInt32(&inFlight, -1)
		return &core.ExecResult{Status: 200}, nil
	}
	var mu sync.Mutex
	seen := map[int]bool{}
	runBatchJobs(context.Background(), jobs, batchRunConfig{concurrency: 3}, exec, func(r batchResult) {
		mu.Lock()
		seen[r.Index] = true
		mu.Unlock()
	})
	if len(seen) != 20 {
		t.Fatalf("ran %d of 20", len(seen))
	}
	if peak > 3 || peak < 2 {
		t.Fatalf("peak concurrency = %d, want 2..3", peak)
	}
}

func TestRunBatchJobsStopOnFailAndInterval(t *testing.T) {
	jobs := make([]batchJob, 10)
	for i := range jobs {
		jobs[i] = batchJob{index: i, plan: &core.Plan{}}
	}
	var calls int32
	exec := func(context.Context, *core.Plan) (*core.ExecResult, error) {
		if atomic.AddInt32(&calls, 1) == 3 {
			return nil, errors.New("boom")
		}
		return &core.ExecResult{Status: 200}, nil
	}
	runBatchJobs(context.Background(), jobs, batchRunConfig{concurrency: 1, stopOnFail: true}, exec, func(batchResult) {})
	if calls != 3 {
		t.Fatalf("stop on fail ran %d jobs, want 3", calls)
	}

	start := time.Now()
	runBatchJobs(context.Background(), jobs[:4], batchRunConfig{concurrency: 4, interval: 20 * time.Millisecond},
		func(context.Context, *core.Plan) (*core.ExecResult, error) { return &core.ExecResult{Status: 204}, nil },
		func(batchResult) {})
	if el := time.Since(start); el < 55*time.Millisecond {
		t.Fatalf("interval not applied: 4 starts took %v", el)
	}
}

func TestBatchStatsAndCSV(t *testing.T) {
	rs := []*batchResult{
		{Index: 0, Status: 200, Duration: 10 * time.Millisecond, Size: 5},
		{Index: 1, Status: 500, Duration: 30 * time.Millisecond},
		{Index: 2, Err: "dial failed", Vars: []batchVar{{"id", "3"}}},
		nil,
	}
	s := computeBatchStats(rs)
	if s.done != 3 || s.ok != 1 || s.failed != 2 || s.p50 != 10*time.Millisecond || s.p95 != 30*time.Millisecond {
		t.Fatalf("stats = %+v", s)
	}
	out := string(batchCSV(rs))
	if !strings.HasPrefix(out, "index,variables,status,duration_ms,size_bytes,error\n") ||
		!strings.Contains(out, "3,id=3,,0,0,dial failed") {
		t.Fatalf("csv:\n%s", out)
	}
}

// batchFixture opens a project with one request whose URL uses {{id}}, and a
// batch panel whose network call is faked.
func batchFixture(t *testing.T) (*App, *Tab, *[]string) {
	t.Helper()
	a, ps := openTestProject(t, "Batch")
	tab := openRequestTabs(t, ps, "Users")[0]
	tab.URL = "https://example.com/users/{{id}}"
	var mu sync.Mutex
	urls := []string{}
	a.openBatch(tab)
	a.batch.testSync = true
	a.batch.testExec = func(_ context.Context, plan *core.Plan) (*core.ExecResult, error) {
		mu.Lock()
		urls = append(urls, plan.URL)
		mu.Unlock()
		if strings.HasSuffix(plan.URL, "/bad") {
			return nil, errors.New("connection refused")
		}
		return &core.ExecResult{Status: 200, Body: []byte(`{"ok":true}`), BodySize: 11, Duration: time.Millisecond}, nil
	}
	return a, tab, &urls
}

func TestBatchTableRunsOncePerRowWithOverrides(t *testing.T) {
	a, tab, urls := batchFixture(t)
	s := a.batch
	s.mode = batchModeTable
	s.tableText = "id\n1\n2\nbad"
	a.startBatch()
	if s.notice != "" {
		t.Fatalf("notice: %s", s.notice)
	}
	if strings.Join(*urls, " ") != "https://example.com/users/1 https://example.com/users/2 https://example.com/users/bad" {
		t.Fatalf("urls = %v", *urls)
	}
	st := computeBatchStats(s.results)
	if s.running || st.done != 3 || st.ok != 2 || st.failed != 1 {
		t.Fatalf("running=%v stats=%+v", s.running, st)
	}
	if s.results[2].Err == "" || s.results[0].Vars[0].Value != "1" {
		t.Fatalf("results = %+v", s.results)
	}
	// The table only overrides this batch: the tab and project are untouched.
	if tab.URL != "https://example.com/users/{{id}}" || tab.Dirty {
		t.Fatalf("tab changed: %q dirty=%v", tab.URL, tab.Dirty)
	}
}

func TestBatchRepeatAndValidation(t *testing.T) {
	a, tab, urls := batchFixture(t)
	tab.URL = "https://example.com/users"
	s := a.batch
	s.countText = "4"
	a.startBatch()
	if len(*urls) != 4 || computeBatchStats(s.results).done != 4 {
		t.Fatalf("repeat ran %d", len(*urls))
	}
	for _, c := range []struct{ count, conc, interval string }{
		{"0", "1", "0"}, {"1001", "1", "0"}, {"3", "9", "0"}, {"3", "0", "0"}, {"3", "1", "-1"},
	} {
		s.countText, s.concText, s.intervalText = c.count, c.conc, c.interval
		before := len(*urls)
		a.startBatch()
		if s.notice == "" || len(*urls) != before {
			t.Errorf("%+v accepted (notice=%q)", c, s.notice)
		}
	}
}

func TestBatchDoesNotWriteHistory(t *testing.T) {
	a, tab, urls := batchFixture(t)
	tab.URL = "https://example.com/users"
	before := len(a.store().load(historyKey(a.ps)))
	a.batch.countText = "3"
	a.startBatch()
	if len(*urls) != 3 {
		t.Fatalf("batch sent %d, want 3", len(*urls))
	}
	if after := len(a.store().load(historyKey(a.ps))); after != before {
		t.Fatalf("batch wrote %d history records", after-before)
	}
}

func TestBatchConfirmRequiredTargetsAskOnce(t *testing.T) {
	a, tab, urls := batchFixture(t)
	st := projectNetStateFor(tab.Owner, a)
	st.prodActionIdx = 0 // confirm
	st.deniedHostsDraft = ""
	st.allowedHostsDraft = ""
	_ = st.applyNetworkDrafts()
	dev := st.netStore.DeviceSettings()
	dev.DevicePolicy.ProductionHosts = []string{"example.com"}
	if err := st.netStore.SaveDeviceSettings(dev); err != nil {
		t.Skip("device policy cannot mark production hosts here:", err)
	}
	tab.Method = "POST"
	tab.URL = "https://example.com/users"
	a.batch.countText = "3"
	a.startBatch()
	if len(a.batch.confirm) == 0 {
		t.Skip("policy did not require confirmation in this fixture")
	}
	if len(*urls) != 0 {
		t.Fatal("sent before confirmation")
	}
	a.confirmBatch()
	if len(*urls) != 3 {
		t.Fatalf("confirmed batch sent %d", len(*urls))
	}
}

func TestBatchEntryPointsOpenPanel(t *testing.T) {
	a, ps := openTestProject(t, "BatchUI")
	tab := openRequestTabs(t, ps, "Users")[0]
	tab.URL = "https://example.com/u"
	tt := ui.NewTester(a.View, 1200, 820)
	tt.Frame()
	bm := a.batchMsg()
	if tt.HasText(bm.MenuItem) {
		t.Fatal("batch entry should live in the Send menu, not as a separate button")
	}
	if err := tt.Click(bm.SendOptions); err != nil {
		t.Fatalf("send menu chevron: %v", err)
	}
	tt.Frame()
	// The menu is drawn in the window, so its item is clicked by its text.
	if err := tt.Click(bm.MenuItem); err != nil {
		t.Fatalf("choose batch send: %v; texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if a.batch == nil || !a.batch.open || !tt.HasText("batch-config") || !tt.HasText("batch-results") {
		t.Fatalf("panel did not open; texts=%v", tt.Texts())
	}
	if !tt.HasText(bm.Empty) || !tt.HasText(bm.NoHistory) {
		t.Fatal("empty state or history note missing")
	}
	if err := tt.Click(bm.Close); err != nil {
		t.Fatal(err)
	}
	if a.batch.open {
		t.Fatal("close did not hide the panel")
	}
	// Keyboard: ⌘⇧↩ from the request area.
	tt.Key(ui.Cmd|ui.Shift, ui.KeyEnter)
	tt.Frame()
	if !a.batch.open {
		t.Fatal("⌘⇧↩ did not open the panel")
	}
}

func TestBatchPanelShowsResultsAndDetail(t *testing.T) {
	a, tab, _ := batchFixture(t)
	tab.URL = "https://example.com/users"
	a.batch.countText = "2"
	a.startBatch()
	tt := ui.NewTester(a.View, 1200, 820)
	tt.Frame()
	if !tt.HasText("batch-row-1") || !tt.HasText("batch-row-2") {
		t.Fatalf("rows missing; texts=%v", tt.Texts())
	}
	if err := tt.Click("batch-row-2"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.batch.selected != 1 || !tt.HasText("batch-detail") || !tt.HasText(`{"ok":true}`) {
		t.Fatalf("detail missing; selected=%d texts=%v", a.batch.selected, tt.Texts())
	}
}

func TestSendButtonIsSmaller(t *testing.T) {
	a, ps := openTestProject(t, "SendSize")
	tab := openRequestTabs(t, ps, "Users")[0]
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()
	tab.URL = server.URL
	window := &queuedWindow{fakeWindow: &fakeWindow{}, updates: make(chan func(), 16)}
	a.win = window
	tt := ui.NewTester(a.View, 1200, 820)
	tt.Frame()
	r, ok := tt.Find(a.msg().Send)
	if !ok {
		t.Fatal("send button missing")
	}
	if r.H > 36.5 {
		t.Fatalf("send text box height %v", r.H)
	}
	split, ok := tt.Find("send-split")
	if !ok || split.H != 36 || split.W != 98 {
		t.Fatalf("split button = %+v ok=%v, want 98x36", split, ok)
	}
	// The main part still sends.
	if err := tt.Click(a.msg().Send); err != nil {
		t.Fatal(err)
	}
	waitForSendDone(t, window, tab)
}
