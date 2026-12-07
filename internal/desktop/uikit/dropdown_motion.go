package uikit

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Drop-down motion is deliberately kept out of motion.go. Menus and selects
// now use MyGo's built-in popup; this file keeps only the trigger chevron and
// the in-page slash menu's collapse motion.

var (
	// SpringDropdown drives the in-page slash menu's collapse motion.
	SpringDropdown = ui.Animation{Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0.16}}

	// SpringDropdownChevron turns the trigger's chevron when a built-in menu
	// opens or closes.
	SpringDropdownChevron = ui.Animation{Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: 0.12}}
)

// Drop-down geometry, in DIPs and degrees.
const (
	// DropdownChevronTurn is the chevron's open angle.
	DropdownChevronTurn float32 = 180
)

// DropdownInlineTransition is for a drop-down drawn in the page's own
// layout rather than in an overlay, as the document slash menu is. It
// collapses its height on the way in and out, so the content below does not
// jump when the menu appears or goes, and fades at the same time.
var DropdownInlineTransition = ui.ElementTransition{
	Animation: &SpringDropdown,
	Enter:     &ui.Motion{Collapse: true, Opacity: 0},
	Exit:      &ui.Motion{Collapse: true, Opacity: 0},
}

// dropdownChevron draws the trigger chevron and turns it to point up while
// the popup is open. The angle is a normal animated value, so it settles and
// stops requesting frames; ReduceMotion jumps it to its target instead. The
// second result is the angle the element shows, which the tests check instead
// of sampling rotated pixels.
func dropdownChevron(c *ui.Context, open bool, color ui.Color) (ui.Element, float32) {
	target := float32(0)
	if open {
		target = DropdownChevronTurn
	}
	// 11 DIP matches the chevron of MenuButton, the shared drop-down trigger.
	ic := ui.Icon(c, IconChevron).FontSize(11).TextColor(color)
	angle := ic.AnimateTo("dropdown-chevron", target, SpringDropdownChevron)
	return ic.Rotate(angle).TransformOrigin(0.5, 0.5), angle
}
