package desktop

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Exercise both overlay scrollbars with enough synthetic rows to overflow.
// Find alone is not proof of reachability: reveal controls, measure their
// clearance from each scrollbar hit lane, and actually delete a visible row.
func TestEnvironmentScrollbarsDoNotCoverActions(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, tc := range []struct {
			w, h int
			zoom float32
			font int
		}{{1200, 900, 1, 14}, {1024, 720, 1.3, 14}, {800, 640, 2, 20}} {
			t.Run(fmt.Sprintf("dark%t/%dx%d/zoom%g/ui%d", dark, tc.w, tc.h, tc.zoom, tc.font), func(t *testing.T) {
				a := setupPreviewProject(t, dark)
				a.mgr.cfg.cfg.Language = string(langSimplifiedChinese)
				a.mgr.cfg.cfg.InterfaceScale = tc.zoom
				a.mgr.cfg.cfg.InterfaceFontSize = tc.font
				a.openNewEnvironment()
				e := a.ps.envUI
				e.idText = "layout-demo"
				e.varRows = nil
				for i := 0; i < 12; i++ {
					e.varRows = append(e.varRows, &envVarRow{ID: nextRowID(), Key: fmt.Sprintf("DEMO_KEY_%02d", i), Value: "example.test"})
				}
				e.secretRows = nil
				for i := 0; i < 8; i++ {
					e.secretRows = append(e.secretRows, &envSecretRow{ID: nextRowID(), Name: fmt.Sprintf("DEMO_TOKEN_%02d", i)})
				}
				tt := ui.NewTester(a.View, tc.w, tc.h)
				tt.Advance(time.Second)
				footer, _ := tt.Find(a.msg().Save)
				outer, _ := tt.Find("environment-editor-scroll")
				if outer.H < 40*tc.zoom {
					t.Fatalf("no usable scroll viewport: %+v", outer)
				}
				reveal := func(label string) ui.Rect {
					t.Helper()
					for i := 0; i < 40; i++ {
						r, ok := tt.Find(label)
						if ok && r.W > 0 && r.H > 0 && r.Y >= outer.Y && r.Y+r.H <= outer.Y+outer.H {
							return r
						}
						tt.Scroll(outer.X+outer.W-8*tc.zoom, outer.Y+outer.H/2, 0, 24*tc.zoom)
						tt.Advance(time.Second)
					}
					t.Fatalf("could not reveal %s", label)
					return ui.Rect{}
				}
				clearance := func(view, action ui.Rect) {
					t.Helper()
					// MyGo reserves 6 DIP thumb + 6 DIP hit-track padding at
					// the right edge. Our 16-DIP lane also clears drag widening.
					if action.X+action.W > view.X+view.W-16*tc.zoom+.5 {
						t.Fatalf("action overlaps scrollbar lane: action=%+v viewport=%+v", action, view)
					}
				}
				firstID := e.varRows[0].ID
				first := reveal("env-remove-var:" + firstID)
				inner, _ := tt.Find("environment-variables-scroll")
				clearance(outer, first)
				clearance(inner, first)
				if out := os.Getenv("PREVIEW_OUT"); out != "" {
					tt.Move(inner.X+inner.W-5*tc.zoom, max(inner.Y, outer.Y)+8*tc.zoom)
					tt.Frame()
					writeRGBA(t, tt.Image(), out, fmt.Sprintf("environment-vars-dark%t-zoom%g.png", dark, tc.zoom))
				}
				if err := tt.Click("env-remove-var:" + firstID); err != nil {
					t.Fatal(err)
				}
				if len(e.varRows) != 11 {
					t.Fatal("visible variable delete action did not run")
				}
				firstID = e.varRows[0].ID
				tt.Scroll(inner.X+inner.W/2, first.Y+first.H/2, 0, 120*tc.zoom)
				tt.Advance(time.Second)
				if after, _ := tt.Find("env-remove-var:" + firstID); after.H > 0 && after.Y >= inner.Y {
					t.Fatal("nested variables viewport did not scroll")
				}
				lastID := e.secretRows[len(e.secretRows)-1].ID
				last := reveal("env-remove-secret:" + lastID)
				clearance(outer, last)
				if after, _ := tt.Find(a.msg().Save); after != footer {
					t.Fatalf("scroll moved fixed footer: %+v -> %+v", footer, after)
				}
				if out := os.Getenv("PREVIEW_OUT"); out != "" {
					tt.Move(outer.X+outer.W-5*tc.zoom, outer.Y+outer.H/2)
					tt.Frame()
					writeRGBA(t, tt.Image(), out, fmt.Sprintf("environment-secrets-dark%t-zoom%g.png", dark, tc.zoom))
				}
				if err := tt.Click("env-remove-secret:" + lastID); err != nil {
					t.Fatal(err)
				}
				if len(e.secretRows) != 7 {
					t.Fatal("visible delete action did not remove the secret name")
				}
			})
		}
	}
}

func TestSettingsRoomierSheetAtActualZoom(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, tc := range []struct {
			w, h int
			zoom float32
		}{{1200, 820, 1}, {1024, 720, 1.3}, {560, 360, 2}} {
			t.Run(fmt.Sprintf("dark%t/%dx%d/zoom%g", dark, tc.w, tc.h, tc.zoom), func(t *testing.T) {
				m, _ := newTestManager(t)
				m.cfg.cfg.Language = string(langSimplifiedChinese)
				m.cfg.cfg.InterfaceFontSize = 20
				if dark {
					m.cfg.cfg.Appearance = "Dark"
				}
				open := true
				tt := ui.NewTester(func(c *ui.Context) {
					applyAppearance(c, m.cfg)
					renderSettings(c, c.Theme(), m.cfg, m.workspacePrefs(), &open, func(string) {})
				}, tc.w, tc.h)
				tt.SetZoom(tc.zoom)
				tt.Advance(time.Second)
				box, _ := tt.Find("settings-sheet-content")
				if box.W <= 0 || box.H <= 0 || box.X < 0 || box.Y < 0 || box.X+box.W > float32(tc.w) || box.Y+box.H > float32(tc.h) {
					t.Fatalf("settings outside viewport: %+v", box)
				}
				if tc.zoom == 1 && (box.W != 720 || box.H != 500) {
					t.Fatalf("settings did not grow: %+v", box)
				}
				viewport, _ := tt.Find("settings-content-scroll")
				if viewport.H < 24*tc.zoom {
					t.Fatalf("no usable settings viewport: %+v", viewport)
				}
				if out := os.Getenv("PREVIEW_OUT"); out != "" {
					writeRGBA(t, tt.Image(), out, fmt.Sprintf("settings-dark%t-zoom%g.png", dark, tc.zoom))
				}
				// In the most constrained layout navigation scrolls too; prove
				// the full zoom control is reachable even when labels stack.
				if tc.zoom == 2 {
					reached := false
					for i := 0; i < 48; i++ {
						control, ok := tt.AccessByRole(ui.RoleMenuButton, m.msg().InterfaceScaleLabel)
						r := control.Bounds
						if ok && r.H >= 40*tc.zoom && r.Y >= viewport.Y && r.Y+r.H <= viewport.Y+viewport.H {
							tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
							if !tt.HasText("2×") {
								t.Fatal("zoom selector did not open after scrolling")
							}
							tt.Key(0, ui.KeyHome)
							tt.Key(0, ui.KeyEnter)
							reached = true
							break
						}
						tt.Scroll(viewport.X+viewport.W/2, viewport.Y+viewport.H/2, 0, 12)
						tt.Advance(time.Second)
					}
					if !reached {
						t.Fatal("zoom reset not reachable on minimum window")
					}
				}

				if err := tt.Click(messagesFor(m.cfg.language()).Done); err != nil {
					t.Fatal(err)
				}
				if open {
					t.Fatal("Done did not dismiss settings")
				}
			})
		}
	}
}
