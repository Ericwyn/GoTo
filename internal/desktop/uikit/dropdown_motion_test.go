package uikit

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func inkBetween(tt *ui.Tester, y0, y1 float32) int {
	img := tt.Image()
	return darkPixels(img, 0, y0, float32(img.Bounds().Dx()), y1)
}

// TestDropdownInlineTransitionCollapses keeps the in-page slash menu's own
// collapse motion. Menu buttons and selects use MyGo's built-in menu runtime,
// not a GoTo-drawn popup.
func TestDropdownInlineTransitionCollapses(t *testing.T) {
	open := false
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Padding(10).Gap(4).Children(func() {
			ui.Text(c, "before")
			if open {
				menu := ui.Column(c).Key("inline-menu").FillWidth().Padding(4).Children(func() {
					ui.Text(c, "Menu item")
				})
				menu.Label("inline-menu").Transition(DropdownInlineTransition)
			}
			ui.Box(c).Height(40)
			ui.Text(c, "after")
		})
	}, 240, 200)
	before, ok := tt.Find("before")
	if !ok {
		t.Fatal("before text not found")
	}

	open = true
	tt.Frame()
	if r, ok := tt.Find("inline-menu"); !ok || r.H != 0 {
		t.Fatalf("the inline menu did not start collapsed: %+v (found %v)", r, ok)
	}
	tt.Advance(400 * time.Millisecond)
	opened, ok := tt.Find("inline-menu")
	if !ok || opened.H <= 0 {
		t.Fatalf("the inline menu never opened: %+v (found %v)", opened, ok)
	}

	bandTop, bandBottom := before.Y+before.H+2, before.Y+before.H+32
	open = false
	tt.Frame()
	if _, ok := tt.Find("inline-menu"); ok {
		t.Fatal("the closed inline menu is still a live element")
	}
	if inkBetween(tt, bandTop, bandBottom) == 0 {
		t.Fatal("the leaving inline menu was not painted")
	}
	tt.Advance(400 * time.Millisecond)
	if inkBetween(tt, bandTop, bandBottom) != 0 {
		t.Fatal("the leaving inline menu was still painted after the spring settled")
	}
}

// TestSelectChevronTurns checks the trigger feedback remains after moving the
// popup itself to MyGo's built-in menu.
func TestSelectChevronTurns(t *testing.T) {
	open := false
	var angle float32
	tt := ui.NewTester(func(c *ui.Context) {
		_, got := dropdownChevron(c, open, ui.Hex("#000000"))
		angle = got
	}, 120, 80)
	if angle != 0 {
		t.Fatalf("closed chevron angle = %v, want 0", angle)
	}
	open = true
	tt.Frame()
	if angle != 0 {
		t.Fatalf("chevron jumped on the opening frame: %v", angle)
	}
	tt.Advance(400 * time.Millisecond)
	if diff := angle - DropdownChevronTurn; diff > 1 || diff < -1 {
		t.Fatalf("open chevron angle = %v, want %v (±1 for the spring overshoot)", angle, DropdownChevronTurn)
	}
	open = false
	tt.Advance(400 * time.Millisecond)
	if angle > 1 || angle < -1 {
		t.Fatalf("closed chevron angle = %v, want 0 (±1 for the spring overshoot)", angle)
	}
}

// TestSelectPopupFlipsAtTheWindowEdge checks the built-in menu keeps MyGo's
// placement: with no room below, it opens above the trigger.
func TestSelectPopupFlipsAtTheWindowEdge(t *testing.T) {
	choice := "Alpha"
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Height(140).Justify(ui.End).Padding(10).Children(func() {
			sel := Select(c, &choice, []string{"Alpha", "Beta", "Gamma"}, SameIcon(IconList))
			sel.Label("edge-trigger").Width(180)
		})
	}, 360, 160)
	tr, ok := tt.Find("edge-trigger")
	if !ok {
		t.Fatal("trigger not found")
	}
	if err := tt.Click("edge-trigger"); err != nil {
		t.Fatalf("click trigger: %v", err)
	}
	option, ok := tt.Find("Gamma")
	if !ok {
		t.Fatal("popup option not found")
	}
	if option.Y >= tr.Y {
		t.Fatalf("popup did not flip above the trigger: option y=%v trigger y=%v", option.Y, tr.Y)
	}
}

// TestSelectDisabledDoesNotOpen checks a disabled trigger keeps its pointer and
// keyboard semantics with the built-in menu.
func TestSelectDisabledDoesNotOpen(t *testing.T) {
	choice := "Alpha"
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Padding(20).Children(func() {
			sel := Select(c, &choice, []string{"Alpha", "Beta", "Gamma"}, SameIcon(IconList))
			sel.Label("disabled-trigger").Width(180).Disabled(true)
		})
	}, 360, 320)
	if err := tt.Click("disabled-trigger"); err != nil {
		t.Fatalf("click trigger: %v", err)
	}
	if tt.HasText("Gamma") {
		t.Fatal("a disabled select opened its popup")
	}
}

// TestSelectPopupClickOutsideCloses checks dismissal remains the built-in
// menu's behavior after the migration.
func TestSelectPopupClickOutsideCloses(t *testing.T) {
	h, tt := newSelectHarness(t, []string{"Alpha", "Beta", "Gamma"}, SameIcon(IconList))
	if err := tt.Click("select-trigger"); err != nil {
		t.Fatalf("click trigger: %v", err)
	}
	tt.ClickAt(350, 310)
	if tt.HasText("Gamma") {
		t.Fatal("a press outside did not close the popup")
	}
	if h.choice != "Alpha" {
		t.Fatalf("a press outside chose %q", h.choice)
	}
}
