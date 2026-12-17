package desktop

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Ericwyn/goto/internal/core"
	"github.com/Ericwyn/goto/internal/desktop/uikit"
)

// timeoutOrigin identifies which layer supplies the overall request deadline
// at execution time. The order mirrors core.ExecuteWithOptions: a positive
// device-local StageTimeouts.TotalTimeout wins, otherwise Plan.Timeout (built
// from the request's own timeout or core.DefaultTimeout) is used.
type timeoutOrigin int

const (
	timeoutOriginDefault timeoutOrigin = iota
	timeoutOriginRequest
	timeoutOriginDeviceTotal
)

// timeoutResolution is the UI-facing answer to "what timeout is actually in
// effect, and where does it come from?". It is deliberately a pure value: no
// window, network request, or config write is involved in computing it.
type timeoutResolution struct {
	Effective   time.Duration
	Origin      timeoutOrigin
	ParseErr    error // raw is not a Go duration; the plan builder rejects it before sending
	NonPositive bool  // raw parses to <= 0; core silently falls back to the built-in default
}

// Valid reports whether the request's draft would be accepted as-is.
func (r timeoutResolution) Valid() bool { return r.ParseErr == nil && !r.NonPositive }

// resolveRequestTimeout mirrors the two-layer deadline resolution performed at
// send time, without changing it:
//
//   - core.BuildTrackedPlanWithOptions / BuildPlanWithOptions set Plan.Timeout
//     from req.Timeout when it is a positive Go duration, otherwise to
//     core.DefaultTimeout (10s). A malformed value fails plan construction;
//     a non-positive one is silently replaced by the 10s default.
//   - core.ExecuteWithOptions (plan.go) uses opts.Timeouts.TotalTimeout when it
//     is > 0, otherwise Plan.Timeout. That total comes from the device-local
//     NetworkStore, not from the request or the project file.
//
// Project defaults.timeout is written into new project.yaml files but is never
// read by any plan builder in this build, so it is deliberately not a source.
// The UI must not claim "project inheritance" that the engine does not apply.
func resolveRequestTimeout(raw string, deviceTotal time.Duration) timeoutResolution {
	var res timeoutResolution
	planTimeout := core.DefaultTimeout
	if s := strings.TrimSpace(raw); s != "" {
		d, err := time.ParseDuration(s)
		switch {
		case err != nil:
			res.ParseErr = err
		case d <= 0:
			res.NonPositive = true
		default:
			planTimeout = d
			res.Origin = timeoutOriginRequest
		}
	}
	if deviceTotal > 0 {
		res.Effective = deviceTotal
		res.Origin = timeoutOriginDeviceTotal
	} else {
		res.Effective = planTimeout
	}
	return res
}

func timeoutSourceLabel(origin timeoutOrigin, nm *networkMessages) string {
	switch origin {
	case timeoutOriginRequest:
		return nm.TimeoutSourceRequest
	case timeoutOriginDeviceTotal:
		return nm.TimeoutSourceDeviceTotal
	default:
		return nm.TimeoutSourceDefault
	}
}

// validateStageTimeoutDrafts reports the first invalid stage-timeout draft
// without touching the device settings. applyNetworkDrafts already validates
// these, but every input handler discarded its error: one bad value silently
// blocked ALL network settings from being saved while the field kept showing
// the rejected text.
func validateStageTimeoutDrafts(st *projectNetworkState, nm *networkMessages) error {
	if st == nil || nm == nil {
		return nil
	}
	fields := []struct {
		label string
		raw   string
		def   time.Duration
	}{
		{nm.DialTimeoutLabel, st.dialTimeoutDraft, core.DefaultDialTimeout},
		{nm.TLSTimeoutLabel, st.tlsTimeoutDraft, core.DefaultTLSHandshakeTimeout},
		{nm.TTFBTimeoutLabel, st.ttfbTimeoutDraft, core.DefaultResponseHeaderTimeout},
	}
	for _, f := range fields {
		if _, err := parseOptionalDuration(f.raw, f.def); err != nil {
			return fmt.Errorf("%s: %w", f.label, err)
		}
	}
	return nil
}

// applyNetworkDraftsFromUI validates and applies the network modal drafts,
// keeping any error visible instead of silently discarding it. Stage-timeout
// errors are surfaced next to the fields (st.timeoutErr); any other save error
// is returned for the modal-level message. Drafts are never rewritten, so the
// last valid device settings stay in effect and the user's text is preserved.
func (st *projectNetworkState) applyNetworkDraftsFromUI(nm *networkMessages) error {
	if st == nil || nm == nil {
		return nil
	}
	if err := validateStageTimeoutDrafts(st, nm); err != nil {
		st.timeoutErr = fmt.Sprintf(nm.NetworkDraftsInvalidFmt, err)
		return err
	}
	st.timeoutErr = ""
	if err := st.applyNetworkDrafts(); err != nil {
		return err
	}
	return nil
}

// renderRequestTimeoutCard is the first card in the Network & TLS modal, for
// the active request. It answers "where do I set the request
// timeout?" with a clearly named entry, its unit/examples, the effective value
// with its source, and inline feedback for a bad value. It renders no network
// request and writes nothing until the user saves the request.
func (a *App) renderRequestTimeoutCard(c *ui.Context, t *ui.Theme, tab *Tab, st *projectNetworkState, nm *networkMessages) {
	p := uikit.PaletteFor(t)
	var devTotal time.Duration
	if st != nil && st.netStore != nil {
		devTotal = st.netStore.DeviceSettings().Timeouts.TotalTimeout
	}

	settingsGroup(c, p, nm.RequestTimeoutHeader, func() {
		settingsNote(c, p, nm.RequestTimeoutScopeHint)
		if tab == nil {
			settingsNote(c, p, nm.TimeoutNoTabHint)
			return
		}
		if settingsInput(c, p, nm.TotalTimeoutLabel, &tab.Timeout, nm.RequestTimeoutPlaceholder).Changed() {
			tab.Dirty = true
		}
		res := resolveRequestTimeout(tab.Timeout, devTotal)
		switch {
		case res.ParseErr != nil:
			settingsNote(c, p, fmt.Sprintf(nm.TimeoutInvalidFmt, res.ParseErr)).TextColor(t.Danger)
		case res.NonPositive:
			settingsNote(c, p, nm.TimeoutNonPositiveFmt).TextColor(t.Danger)
		default:
			settingsNote(c, p, fmt.Sprintf(nm.TimeoutEffectiveFmt, res.Effective.String(), timeoutSourceLabel(res.Origin, nm))).TextColor(p.Text)
		}
		settingsNote(c, p, nm.RequestTimeoutUnitHint)
		settingsNote(c, p, nm.TimeoutEntryHint)
	})
}

// Stage timeouts belong to this device, not the active request.
func (a *App) renderStageTimeoutCard(c *ui.Context, t *ui.Theme, st *projectNetworkState, nm *networkMessages) {
	if st == nil || nm == nil {
		return
	}
	p := uikit.PaletteFor(t)
	settingsGroup(c, p, nm.StageTimeoutsHeader, func() {
		settingsNote(c, p, nm.StageTimeoutsNote)
		for _, field := range []struct {
			label    string
			value    *string
			fallback time.Duration
		}{
			{nm.DialTimeoutLabel, &st.dialTimeoutDraft, core.DefaultDialTimeout},
			{nm.TLSTimeoutLabel, &st.tlsTimeoutDraft, core.DefaultTLSHandshakeTimeout},
			{nm.TTFBTimeoutLabel, &st.ttfbTimeoutDraft, core.DefaultResponseHeaderTimeout},
		} {
			if settingsInput(c, p, field.label, field.value, field.fallback.String()).Changed() {
				a.applyNetworkEdit(st, nm)
			}
		}
		if st.timeoutErr != "" {
			settingsNote(c, p, st.timeoutErr).TextColor(t.Danger)
		}
	})
}

// networkModalTab is the request whose overall timeout the Network & TLS
// dialog edits: the active tab when it is a request, otherwise nil (the
// dialog then explains where the per-request timeout is set).
func (a *App) networkModalTab() *Tab {
	if a == nil || a.ps == nil {
		return nil
	}
	if tab := a.ps.activeTab(); tab != nil && tab.Kind == "request" {
		return tab
	}
	return nil
}
