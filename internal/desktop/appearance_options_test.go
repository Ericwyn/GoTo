package desktop

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/desktop/uikit"
)

func TestAppearanceOptionsPersistAndNormalize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := newConfigStore(path)
	if cfg.interfaceScale() != 1 || cfg.separateTitleBar() {
		t.Fatal("old/empty config must keep the current UI")
	}
	for _, scale := range interfaceScales {
		cfg.setInterfaceScale(scale)
		cfg.setSeparateTitleBar(true)
		reloaded := newConfigStore(path)
		if reloaded.interfaceScale() != scale || !reloaded.separateTitleBar() {
			t.Fatalf("not persisted at %g: %+v", scale, reloaded.cfg)
		}
	}
	for _, invalid := range []float32{0, -1, 0.5, 1.25, 3, float32(math.NaN()), float32(math.Inf(1))} {
		cfg.cfg.InterfaceScale = invalid
		if cfg.interfaceScale() != 1 {
			t.Fatalf("invalid scale %g did not fall back", invalid)
		}
	}
	cfg.setInterfaceScale(1)
	cfg.setSeparateTitleBar(false)
	if reloaded := newConfigStore(path); reloaded.interfaceScale() != 1 || reloaded.separateTitleBar() {
		t.Fatal("reset not persisted")
	}
}

func TestAppearanceSettingsControls(t *testing.T) {
	for _, lang := range []language{langEnglish, langSimplifiedChinese} {
		t.Run(string(lang), func(t *testing.T) {
			cfg := newConfigStore(filepath.Join(t.TempDir(), "config.json"))
			m := messagesFor(lang)
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Width(340).Gap(10).Children(func() {
					settingsCategoryContent(c, uikit.PaletteFor(c.Theme()), m, settingsCategoryAppearance, cfg, nil, nil)
				})
			}, 680, 1000)
			for _, scale := range interfaceScales {
				if err := tt.Click(interfaceScaleLabel(cfg.interfaceScale())); err != nil {
					t.Fatal(err)
				}
				// Exercise the actual popup and selection, not the config setter.
				tt.Key(0, ui.KeyHome)
				for _, v := range interfaceScales {
					if v == scale {
						break
					}
					tt.Key(0, ui.KeyDown)
				}
				tt.Key(0, ui.KeyEnter)
				if got := newConfigStore(cfg.path).interfaceScale(); got != scale {
					t.Fatalf("selection %g persisted %g", scale, got)
				}
			}
			for _, enabled := range []bool{true, false} {
				if err := tt.Click(m.SeparateTitleBarToggle); err != nil {
					t.Fatal(err)
				}
				if cfg.separateTitleBar() != enabled || newConfigStore(cfg.path).separateTitleBar() != enabled {
					t.Fatalf("title bar toggle did not persist %v", enabled)
				}
			}
		})
	}
}

func TestInterfaceZoomSharedWithoutLosingEdits(t *testing.T) {
	m, _ := newTestManager(t)
	m.cfg.onScaleChanged = m.invalidateWindows
	m.showWelcome("")
	for i := 0; i < 2; i++ {
		if err := m.openProject(writeProject(t, fmt.Sprint("Zoom", i))); err != nil {
			t.Fatal(err)
		}
		a := m.workspaces[i]
		if _, err := a.ps.newRequest(); err != nil {
			t.Fatal(err)
		}
		a.ps.activeTab().BodyText = "unsaved zoom test"
		a.ps.activeTab().Dirty = true
	}
	before := make([]int, len(m.workspaces))
	for i, a := range m.workspaces {
		before[i] = a.win.(*fakeWindow).updates
	}
	welcomeUpdates := m.welcome.win.(*fakeWindow).updates
	m.cfg.setInterfaceScale(1.5)
	for i, a := range m.workspaces {
		if a.win.(*fakeWindow).updates <= before[i] {
			t.Fatal("another window was not invalidated")
		}
		if tab := a.ps.activeTab(); !tab.Dirty || tab.BodyText != "unsaved zoom test" {
			t.Fatal("zoom lost unsaved edits")
		}
		tt := ui.NewTester(a.View, 1200, 820)
		r, ok := tt.Find("GoTo")
		if !ok || r.X < 17 { // 14 logical DIPs × 1.5; macOS uses 12.
			t.Fatalf("workspace did not apply zoom: %+v", r)
		}
	}
	if m.welcome.win.(*fakeWindow).updates <= welcomeUpdates {
		t.Fatal("hidden welcome was not invalidated")
	}
	var size float32
	tt := ui.NewTester(func(c *ui.Context) {
		m.welcome.view(c)
		size, _ = c.Size()
	}, 720, 640)
	tt.Frame()
	if math.Abs(float64(size-480)) > .1 {
		t.Fatalf("welcome zoom size = %g, want 480", size)
	}
}

type titleBarTestWindow struct {
	fakeWindow
	minimized int
	maximized bool
}

func (w *titleBarTestWindow) Minimize()         { w.minimized++ }
func (w *titleBarTestWindow) ToggleMaximize()   { w.maximized = !w.maximized }
func (w *titleBarTestWindow) IsMaximized() bool { return w.maximized }

func TestSeparateTitleBarLayoutAndActions(t *testing.T) {
	for _, lang := range []language{langEnglish, langSimplifiedChinese} {
		for _, scale := range interfaceScales {
			t.Run(fmt.Sprintf("%s/%g", lang, scale), func(t *testing.T) {
				w := &titleBarTestWindow{}
				m := messagesFor(lang)
				tt := ui.NewTester(func(c *ui.Context) {
					c.SetZoom(scale)
					ui.Column(c).Fill().Children(func() {
						renderWindowTitleBar(c, w, "GoTo — 标题栏", m)
						ui.Text(c, "workbench")
					})
				}, 1024, 640)
				tt.SetScale(2)
				bar, ok := tt.Find("window-titlebar")
				if !ok || bar.Y != 0 || bar.W != 1024 || math.Abs(float64(bar.H-40)) > .1 {
					t.Fatalf("bar not independent: %+v", bar)
				}
				title, found := tt.Find("GoTo — 标题栏")
				if !found || math.Abs(float64(title.X-bar.X-12)) > .1 {
					t.Fatalf("title should start at the left inset without a second logo: %+v", title)
				}
				body, _ := tt.Find("workbench")
				if body.Y < bar.H {
					t.Fatalf("bar overlaps workbench: %+v %+v", bar, body)
				}
				if !windowDragTarget(tt, 200, 18) {
					t.Fatal("title area is not a drag region")
				}
				for _, label := range []string{m.WindowMinimize, m.WindowMaximize, m.WindowClose} {
					if windowDragAtLabel(t, tt, label) {
						t.Fatalf("button %s drags", label)
					}
					r, _ := tt.Find(label)
					// Window chrome is fixed in window DIPs, independent of
					// content zoom and the monitor's physical pixel density.
					if math.Abs(float64(r.W-24)) > .1 || math.Abs(float64(r.H-24)) > .1 {
						t.Fatalf("button size at zoom %g: %+v, want 24 square", scale, r)
					}
					if math.Abs(float64(r.Y+r.H/2-bar.H/2)) > .1 {
						t.Fatalf("button not vertically centered: %+v in %+v", r, bar)
					}
					if r.X < 0 || r.X+r.W > 1024 || r.Y+r.H > bar.H {
						t.Fatalf("button outside titlebar: %+v", r)
					}
				}
				minimize, _ := tt.Find(m.WindowMinimize)
				maximize, _ := tt.Find(m.WindowMaximize)
				close, _ := tt.Find(m.WindowClose)
				for _, gap := range []float32{maximize.X - minimize.X - minimize.W, close.X - maximize.X - maximize.W} {
					if math.Abs(float64(gap-6)) > .1 {
						t.Fatalf("button gap at zoom %g = %g, want 6", scale, gap)
					}
				}
				if math.Abs(float64(bar.W-close.X-close.W-12)) > .1 {
					t.Fatalf("right inset changed with zoom: close=%+v bar=%+v", close, bar)
				}
				if err := tt.Click(m.WindowMinimize); err != nil || w.minimized != 1 {
					t.Fatalf("minimize: %v", err)
				}
				if err := tt.Click(m.WindowMaximize); err != nil || !w.maximized {
					t.Fatalf("maximize: %v", err)
				}
				if err := tt.Click(m.WindowRestore); err != nil || w.maximized {
					t.Fatalf("restore: %v", err)
				}
				if err := tt.Click(m.WindowClose); err != nil || !w.destroyed {
					t.Fatalf("close: %v", err)
				}
			})
		}
	}
}

// Changing the shared appearance zoom must resize content, never window chrome.
func TestSeparateTitleBarStaysFixedDuringZoomChanges(t *testing.T) {
	zoom := float32(1)
	m := messagesFor(langEnglish)
	w := &titleBarTestWindow{}
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetZoom(zoom)
		ui.Column(c).Fill().Children(func() {
			renderWindowTitleBar(c, w, "Fixed title", m)
			ui.Box(c).Size(100, 100).Label("zoomed-content")
		})
	}, 1024, 640)
	baseline, _ := tt.Find(m.WindowClose)
	title, _ := tt.Find("Fixed title")
	for _, deviceScale := range []float32{1, 2} {
		tt.SetScale(deviceScale)
		for _, next := range interfaceScales {
			zoom = next
			tt.Frame()
			button, _ := tt.Find(m.WindowClose)
			text, _ := tt.Find("Fixed title")
			content, _ := tt.Find("zoomed-content")
			for _, delta := range []float32{button.X - baseline.X, button.Y - baseline.Y, button.W - baseline.W, button.H - baseline.H, text.H - title.H, content.W - 100*zoom, content.Y - 40} {
				if math.Abs(float64(delta)) > .1 {
					t.Fatalf("zoom %g / device scale %g: chrome=%+v title=%+v content=%+v", zoom, deviceScale, button, text, content)
				}
			}
		}
	}
}

func TestSeparateTitleBarCreationAndDirtyCloseGuard(t *testing.T) {
	m, _ := newTestManager(t)
	var specs []windowSpec
	m.newWindow = func(s windowSpec) window {
		specs = append(specs, s)
		return &titleBarTestWindow{}
	}
	m.showWelcome("")
	m.cfg.setSeparateTitleBar(true)
	if m.welcome.separateTitleBar {
		t.Fatal("existing welcome changed creation-time decoration")
	}
	if err := m.openProject(writeProject(t, "Title bar")); err != nil {
		t.Fatal(err)
	}
	a := m.workspaces[0]
	if !a.separateTitleBar || !specs[1].SeparateTitleBar {
		t.Fatal("new project did not receive the preference")
	}
	m.cfg.setSeparateTitleBar(false)
	if !a.separateTitleBar {
		t.Fatal("existing window changed decoration")
	}
	if _, err := a.ps.newRequest(); err != nil {
		t.Fatal(err)
	}
	a.ps.activeTab().Dirty = true
	tt := ui.NewTester(a.View, 1200, 820)
	if err := tt.Click(a.msg().WindowClose); err != nil {
		t.Fatal(err)
	}
	if a.win.IsDestroyed() || a.closeGuard == nil || !a.closeGuard.active {
		t.Fatal("titlebar close bypassed the unsaved-edit guard")
	}
	for _, chrome := range []bool{false, true} {
		for _, separate := range []bool{false, true} {
			opts := nativeWindowOptions(windowSpec{Chrome: chrome, SeparateTitleBar: separate})
			if opts.Frameless || opts.HideWindowButtons != separate || ((chrome || separate) && opts.TitleBarStyle != mygo.TitleBarHidden) {
				t.Fatalf("incorrect native decoration: %+v", opts)
			}
		}
	}
	// A newly created chooser must use the same decoration preference too.
	m.welcome.win.Close()
	m.cfg.setSeparateTitleBar(true)
	m.showWelcome("")
	if !m.welcome.separateTitleBar || !specs[len(specs)-1].SeparateTitleBar {
		t.Fatal("new welcome did not receive the preference")
	}
}

// These are actual MyGo native view rasterizations, not a web reimplementation
// and not OS-window/IME evidence. PREVIEW_OUT optionally exports them for QA.
func TestAppearanceNativePreviews(t *testing.T) {
	out := os.Getenv("PREVIEW_OUT")
	for _, scale := range interfaceScales {
		for _, lang := range []language{langEnglish, langSimplifiedChinese} {
			m, _ := newTestManager(t)
			m.cfg.cfg.Language = string(lang)
			m.cfg.cfg.InterfaceScale = scale
			m.cfg.cfg.SeparateTitleBar = true
			m.showWelcome("")
			w := m.welcome
			w.showSettings = true
			for _, size := range [][2]int{{720, 640}, {560, 360}} {
				tt := ui.NewTester(w.view, size[0], size[1])
				done, ok := tt.Find(w.msg().Done)
				if !ok || done.Y < 0 || done.Y+done.H > float32(size[1]) {
					t.Fatalf("Done inaccessible at %v scale %g: %+v", size, scale, done)
				}
				// Find alone can locate clipped content. Scroll the actual
				// settings viewport, then prove the zoom control still opens
				// and resets via its real popup at every size and zoom.
				opened := false
				for attempt := 0; attempt < 40; attempt++ {
					viewport, _ := tt.Find("settings-content-scroll")
					zoom, ok := tt.Find(interfaceScaleLabel(scale))
					if ok && zoom.H > 0 && zoom.X >= 0 && zoom.X+zoom.W <= float32(size[0]) && zoom.Y+zoom.H/2 >= viewport.Y && zoom.Y+zoom.H/2 < viewport.Y+viewport.H {
						_ = tt.Click(interfaceScaleLabel(scale))
						if tt.HasText("1.1×") && tt.HasText("1.4×") {
							opened = true
							break
						}
					}
					tt.Scroll(viewport.X+viewport.W/2, viewport.Y+viewport.H/2, 0, 16)
				}
				if !opened {
					writeRGBA(t, tt.Image(), out, "unreachable.png")
					for _, label := range []string{"settings-content-scroll", w.msg().SettingsTitle, w.msg().Done, w.msg().AppearanceSystem, interfaceScaleLabel(scale)} {
						r, _ := tt.Find(label)
						t.Logf("%s: %+v", label, r)
					}
					t.Fatalf("zoom popup unreachable at %v scale %g", size, scale)
				}
				// A reset must actually change the shared preference, not just
				// expose a trigger that is clipped by the scroll viewport.
				tt.Key(0, ui.KeyHome)
				tt.Key(0, ui.KeyEnter)
				if m.cfg.interfaceScale() != 1 {
					t.Fatalf("zoom reset failed at %v scale %g", size, scale)
				}
				if err := tt.Click(w.msg().Done); err != nil || w.showSettings {
					t.Fatalf("Done did not close at %v scale %g: %v", size, scale, err)
				}
				m.cfg.cfg.InterfaceScale = scale
				w.showSettings = true
				tt.Frame()
				if size[0] == 720 && (scale == 1 || scale == 1.5 || scale == 2) {
					writeRGBA(t, tt.Image(), out, fmt.Sprintf("appearance-%s-%gx.png", lang, scale))
				}
			}
		}
	}
	for _, dark := range []bool{false, true} {
		a := setupPreviewProject(t, dark)
		a.separateTitleBar = true
		a.win = &titleBarTestWindow{}
		a.ps.active = 3
		for _, scale := range []float32{1, 1.5, 2} {
			a.mgr.cfg.cfg.InterfaceScale = scale
			writeRGBA(t, ui.Render(a.View, 1440, 1000, 1), out, fmt.Sprintf("workbench-dark%v-%gx.png", dark, scale))
		}
	}
}
