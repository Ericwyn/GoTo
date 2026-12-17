package desktop

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/core"
)

// The request editor no longer carries a timeout badge or a Settings tab:
// network, proxy, TLS and timeout options live in Settings > Network & TLS.
func TestRequestEditorHasNoTimeoutBadgeOrSettingsTab(t *testing.T) {
	a, ps := openTestProject(t, "NoTimeoutBadge")
	tab := openRequestTabs(t, ps, "Req")[0]
	tab.URL = "https://example.com/api"
	// Hide the rail so its Settings (gear) button does not match below.
	a.sidebarHidden = true
	tt := ui.NewTester(a.View, 1200, 820)
	tt.Frame()
	for _, gone := range []string{"Timeout 10s", "Settings"} {
		if tt.HasText(gone) {
			t.Fatalf("%q still rendered in the request editor; texts=%v", gone, tt.Texts())
		}
	}
	for _, kept := range []string{a.msg().ParamsTab, a.msg().TestsTab} {
		if !tt.HasText(kept) {
			t.Fatalf("request tab %q missing; texts=%v", kept, tt.Texts())
		}
	}
}

// Settings has a Network & TLS category that edits the active request's
// overall timeout and the device network settings.
func TestSettingsNetworkCategoryForActiveRequest(t *testing.T) {
	a, ps := openTestProject(t, "NetworkInSettings")
	tab := openRequestTabs(t, ps, "Req")[0]
	tab.Timeout = "3s"
	nm := a.networkMsg()

	tt := ui.NewTester(a.View, 1200, 820)
	tt.Frame()
	if err := tt.Click(a.msg().Settings); err != nil {
		t.Fatalf("open settings: %v", err)
	}
	if err := tt.Click(settingsCategoryTitles(langEnglish)[settingsCategoryNetwork]); err != nil {
		t.Fatalf("choose Network & TLS: %v; texts=%v", err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasText("network-settings-pane") || !tt.HasText(nm.RequestTimeoutHeader) || tt.HasText(nm.TimeoutNoTabHint) {
		t.Fatalf("network category missing the active request's timeout card; texts=%v", tt.Texts())
	}
	// Fields save as they change, so the pane has no second save button.
	if !tt.HasText(nm.NetworkSaveHint) || tt.HasText("Apply & Save Device Network Settings") {
		t.Fatalf("auto-save hint missing or save button still shown; texts=%v", tt.Texts())
	}
	// The project menu no longer carries a separate entry.
	a.showSettings = false
	tt.Frame()
	if err := tt.Click(ps.name()); err != nil {
		t.Fatal(err)
	}
	if tt.HasText(nm.NetworkBtn) {
		t.Fatal("project menu still has a Network & TLS entry")
	}
}

// The response Network view's shortcut opens Settings at Network & TLS.
func TestOpenNetworkSettingsJumpsToCategory(t *testing.T) {
	a, ps := openTestProject(t, "NetworkJump")
	ps.active = -1
	a.openNetworkSettingsModal(ps)
	tt := ui.NewTester(a.View, 1200, 820)
	tt.Frame()
	if !a.showSettings || !tt.HasText("network-settings-pane") || !tt.HasText(a.networkMsg().TimeoutNoTabHint) {
		t.Fatalf("settings did not open at Network & TLS; texts=%v", tt.Texts())
	}
	if a.settingsJump != 0 {
		t.Fatalf("jump not consumed: %d", a.settingsJump)
	}
}

// The project chooser has no project, so its Network & TLS category explains
// where the settings become available instead of drawing an empty form.
func TestWelcomeSettingsNetworkCategoryNeedsProject(t *testing.T) {
	m, _ := newTestManager(t)
	m.showWelcome("")
	m.welcome.showSettings = true
	tt := ui.NewTester(m.welcome.view, 720, 640)
	tt.Frame()
	if err := tt.Click(settingsCategoryTitles(langEnglish)[settingsCategoryNetwork]); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(m.msg().NetworkNeedsProject) {
		t.Fatalf("missing hint; texts=%v", tt.Texts())
	}
}

// At narrow and default window sizes, wide rows wrap instead of running past
// the settings content pane (the right edge used to clip checkboxes/inputs).
func TestNetworkSettingsPaneStaysInsideContent(t *testing.T) {
	for _, lang := range []language{langSimplifiedChinese, langEnglish} {
		for _, size := range [][2]int{{900, 640}, {1200, 800}} {
			a, ps := openTestProject(t, "NetworkFit")
			a.mgr.cfg.cfg.Language = string(lang)
			openRequestTabs(t, ps, "Req")
			a.openNetworkSettingsModal(ps)
			tt := ui.NewTester(a.View, size[0], size[1])
			tt.Advance(time.Second)
			pane, ok := tt.Find("settings-content-scroll")
			if !ok {
				t.Fatal("content pane missing")
			}
			nm := a.networkMsg()
			// Scroll to each control: Find alone also matches clipped, zero-size labels.
			reveal := func(role ui.Role, label string) ui.AccessInfo {
				t.Helper()
				for range 32 {
					control, found := tt.AccessByRole(role, label)
					r := control.Bounds
					if found && r.H >= 24 {
						if r.W <= 0 || r.X < pane.X+12 || r.X+r.W > pane.X+pane.W-28 {
							t.Fatalf("%s %v: %q outside card: %+v pane=%+v", lang, size, label, r, pane)
						}
						return control
					}
					tt.Scroll(pane.X+pane.W/2, pane.Y+pane.H/2, 0, pane.H/2)
					tt.Advance(time.Second)
				}
				t.Fatalf("%s %v: %q unreachable", lang, size, label)
				return ui.AccessInfo{}
			}
			first := reveal(ui.RoleTextField, nm.TotalTimeoutLabel).Bounds
			for _, label := range []string{nm.DialTimeoutLabel, nm.TLSTimeoutLabel, nm.TTFBTimeoutLabel} {
				r := reveal(ui.RoleTextField, label).Bounds
				if r.X != first.X || r.W != first.W {
					t.Fatalf("%q not aligned: %v vs %v", label, r, first)
				}
			}
			for _, label := range []string{nm.RedirectFollowOpt, nm.RedirectNoneOpt, nm.RedirectSameOriginOpt} {
				reveal(ui.RoleRadio, label)
			}
			reveal(ui.RoleTextField, nm.MaxRedirectsLabel)
			reveal(ui.RoleCheckBox, nm.SendJarCookiesLabel)
			reveal(ui.RoleButton, nm.OpenCookieJarBtn)
			reveal(ui.RoleMenuButton, nm.ProxyModeLabel)
			reveal(ui.RoleCheckBox, nm.UseSystemCALabel)
			reveal(ui.RoleTextField, nm.SNIServerNameLabel)
			choice := reveal(ui.RoleMenuButton, nm.ProdActionLabel)
			if choice.Value != nm.ProdConfirmOpt {
				t.Fatalf("unexpected production policy: %s", choice.Value)
			}
			r := choice.Bounds
			tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
			if !tt.HasText(nm.ProdAllowOpt) {
				t.Fatal("production menu did not open")
			}
			tt.Key(0, ui.KeyHome)
			tt.Key(0, ui.KeyDown)
			tt.Key(0, ui.KeyEnter)
			tt.Advance(time.Second)
			if got := projectNetStateFor(ps, a).netStore.DeviceSettings().DevicePolicy.ProductionAction; got != core.ActionAllowReadOnly {
				t.Fatalf("selected production policy not saved: %s", got)
			}
			reveal(ui.RoleCheckBox, nm.EnforceTLSVerifyLabel)
			reveal(ui.RoleCheckBox, nm.RequireHTTPSCredsLabel)
		}
	}
}
