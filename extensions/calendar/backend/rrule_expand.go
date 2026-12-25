package backend

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/emersion/go-ical"
	"github.com/ollisulopuisto/postilaatikko/internal/recurrencebounded"
)

// ExpandInRange expands a stored Event into concrete EventInstances within
// `[from, to]`. Non-recurring events return at most one instance; recurring
// events return zero or more via `Component.RecurrenceSet(loc).Between(...)`.
// RECURRENCE-ID overrides REPLACE the matching default-expanded instance
// (matched by occurrence start time = override's RECURRENCE-ID).
//
// Returns instances sorted by InstanceStartUnix ASC. The rule comes from the
// calendar's server, or from a stranger's invitation, so the work has a limit:
// an event that needs more is an error.
func ExpandInRange(ev Event, overrides []EventOverride, from, to time.Time) ([]EventInstance, error) {
	iterations := maxLocalIterations
	return expandInRange(context.Background(), ev, overrides, from, to, maxLocalInstances, &iterations)
}

const (
	// Enough for an hourly event over a year on screen, begun 20 years ago.
	// This much work takes about 30 ms.
	maxLocalInstances  = 10_000
	maxLocalIterations = 1_500_000
)

// ExpandInRangeBounded caps returned instances and iterator work for authenticated
// remote reads. Exceeding a bound returns an error, never a misleading partial list.
func ExpandInRangeBounded(ctx context.Context, ev Event, overrides []EventOverride, from, to time.Time, maxInstances, maxIterations int) ([]EventInstance, error) {
	if ctx == nil || maxInstances < 1 || maxIterations < 1 {
		return nil, fmt.Errorf("bounded recurrence requires context and positive limits")
	}
	return expandForRemote(ctx, ev, overrides, from, to, maxInstances, &maxIterations)
}

var errInputBudget = errors.New("recurrence input budget exceeded")

// everyMinute tells a rule no calendar app makes: an event each minute or second.
func everyMinute(rule string) bool {
	rule = strings.ToUpper(rule)
	return strings.Contains(rule, "FREQ=MINUTELY") || strings.Contains(rule, "FREQ=SECONDLY")
}

// expandForRemote also limits the size of the stored event.
func expandForRemote(ctx context.Context, ev Event, overrides []EventOverride, from, to time.Time, maxInstances int, remainingIterations *int) ([]EventInstance, error) {
	if ev.RRuleText != "" && (len(ev.ICSBlob) > 1024*1024 || len(overrides) > 1000) {
		return nil, errInputBudget
	}
	return expandInRange(ctx, ev, overrides, from, to, maxInstances, remainingIterations)
}

func expandInRange(ctx context.Context, ev Event, overrides []EventOverride, from, to time.Time, maxInstances int, remainingIterations *int) ([]EventInstance, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if from.After(to) {
		return nil, nil
	}

	// Non-recurring: include if the event overlaps the window.
	if ev.RRuleText == "" {
		evStart := time.Unix(ev.DTStartUnix, 0)
		evEnd := time.Unix(ev.DTEndUnix, 0)
		if evEnd.Before(from) || evStart.After(to) {
			return nil, nil
		}
		return []EventInstance{{
			Event:             ev,
			InstanceStartUnix: ev.DTStartUnix,
			InstanceEndUnix:   ev.DTEndUnix,
		}}, nil
	}

	// Recurring: re-parse the master ICS blob, run RecurrenceSet,
	// generate the occurrence list in window, then apply overrides.
	loc := resolveLocation(ev.TZName)
	dec := ical.NewDecoder(strings.NewReader(ev.ICSBlob))
	cal, err := dec.Decode()
	if err != nil {
		return nil, fmt.Errorf("rrule_expand: decode master ICS: %w", err)
	}
	events := cal.Events()
	if len(events) == 0 {
		return nil, fmt.Errorf("rrule_expand: master ICS has no VEVENT")
	}

	// Pick the VEVENT without RECURRENCE-ID (the master).
	var masterEv *ical.Event
	for i := range events {
		if events[i].Props.Get(ical.PropRecurrenceID) == nil {
			e := events[i]
			masterEv = &e
			break
		}
	}
	if masterEv == nil {
		// Edge case — treat the first as master.
		first := events[0]
		masterEv = &first
	}

	// RFC 5545 allows EXDATE/RDATE to carry a comma-separated list in one
	// property, but go-ical's RecurrenceSet parses each property's whole value
	// with a single time.Parse and errors on the comma — which would drop the
	// entire calendar. Split multi-value props into single-value props first.
	splitMultiValueDateLists(masterEv)

	for _, prop := range masterEv.Props.Values(ical.PropRecurrenceRule) {
		if err := recurrencebounded.ValidateRuleText(prop.Value); err != nil {
			return nil, err
		}
	}
	set, err := masterEv.RecurrenceSet(loc)
	if err != nil {
		return nil, fmt.Errorf("rrule_expand: build recurrence set: %w", err)
	}

	if set == nil {
		return nil, fmt.Errorf("rrule_expand: missing recurrence set")
	}
	occurrences, err := recurrencebounded.Between(ctx, set, from, to, maxInstances, remainingIterations)
	if err != nil {
		return nil, err
	}

	// Index overrides by their RECURRENCE-ID for O(1) lookup. Multiple
	// overrides at the same instant shouldn't happen; if they do, the last
	// one wins (per RFC 5545, the most recent definition).
	overrideByInstant := make(map[int64]EventOverride, len(overrides))
	for _, ov := range overrides {
		overrideByInstant[ov.RecurrenceIDUnix] = ov
	}

	// Compute the event's duration once so override-less instances can
	// inherit it. Override instances supply their own DTSTART/DTEND.
	masterDuration := time.Duration(ev.DTEndUnix-ev.DTStartUnix) * time.Second

	out := make([]EventInstance, 0, len(occurrences))
	for _, occ := range occurrences {
		instUnix := occ.Unix()
		if ov, ok := overrideByInstant[instUnix]; ok {
			// Apply override: parse its ICS, extract DTSTART/DTEND/SUMMARY,
			// build an EventInstance using overrides where present and
			// master values where absent.
			inst, err := applyOverride(ev, ov)
			if err != nil {
				// Skip malformed override; fall back to default expansion.
				out = append(out, EventInstance{
					Event:             ev,
					InstanceStartUnix: instUnix,
					InstanceEndUnix:   instUnix + int64(masterDuration.Seconds()),
				})
				continue
			}
			out = append(out, inst)
			continue
		}
		out = append(out, EventInstance{
			Event:             ev,
			InstanceStartUnix: instUnix,
			InstanceEndUnix:   instUnix + int64(masterDuration.Seconds()),
		})
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].InstanceStartUnix < out[j].InstanceStartUnix
	})

	return out, nil
}

// splitMultiValueDateLists rewrites EXDATE/RDATE properties on the master
// VEVENT so that each property carries a single date value. RFC 5545 permits
// a comma-separated list in one property (e.g. EXDATE:20250501T084500,
// 20250502T084500), and Postilaatikko's own instance-delete writes coalesce that way,
// but go-ical's RecurrenceSet calls time.Parse on the whole value and fails on
// the comma. Each split prop clones the original's Params so TZID / VALUE=DATE
// semantics are preserved per value. Single-value props are left untouched.
// This mutates the in-memory master only — never the stored ICS blob.
func splitMultiValueDateLists(comp *ical.Event) {
	for _, name := range []string{ical.PropExceptionDates, ical.PropRecurrenceDates} {
		props := comp.Props.Values(name)
		if len(props) == 0 {
			continue
		}
		expanded := make([]ical.Prop, 0, len(props))
		for _, p := range props {
			if !strings.Contains(p.Value, ",") {
				expanded = append(expanded, p)
				continue
			}
			for _, v := range strings.Split(p.Value, ",") {
				v = strings.TrimSpace(v)
				if v == "" {
					continue
				}
				expanded = append(expanded, ical.Prop{
					Name:   p.Name,
					Params: cloneParams(p.Params),
					Value:  v,
				})
			}
		}
		comp.Props[name] = expanded
	}
}

// cloneParams deep-copies a Params map so split EXDATE/RDATE props don't share
// (and thus can't mutate) one another's parameter slices.
func cloneParams(src ical.Params) ical.Params {
	if src == nil {
		return nil
	}
	dst := make(ical.Params, len(src))
	for k, v := range src {
		dst[k] = append([]string(nil), v...)
	}
	return dst
}

// resolveLocation looks up the IANA timezone name; returns time.Local on
// empty or unknown names so expansion still works (just less correct for
// DST around floating events).
func resolveLocation(tzName string) *time.Location {
	// tz-less recurring events (all-day / floating) expand in the configured
	// display tz, matching how the frontend buckets days. An explicit, valid
	// TZID still wins.
	if tzName == "" {
		return configuredTZ()
	}
	loc, err := time.LoadLocation(tzName)
	if err != nil {
		return configuredTZ()
	}
	return loc
}

// applyOverride parses an override's ICS blob and merges its non-empty
// fields onto the master to produce one EventInstance. Override semantics
// per RFC 5545 §3.8.4.4: an override is a full VEVENT — the fields it
// specifies replace the corresponding master fields for that instance only.
func applyOverride(master Event, ov EventOverride) (EventInstance, error) {
	dec := ical.NewDecoder(strings.NewReader(ov.ICSBlob))
	cal, err := dec.Decode()
	if err != nil {
		return EventInstance{}, err
	}
	events := cal.Events()
	if len(events) == 0 {
		return EventInstance{}, fmt.Errorf("override ICS has no VEVENT")
	}
	ev := events[0]

	loc := resolveLocation(master.TZName)
	dtstartProp := ev.Props.Get(ical.PropDateTimeStart)
	if dtstartProp != nil {
		if tz := dtstartProp.Params.Get(ical.ParamTimezoneID); tz != "" {
			if l, lerr := time.LoadLocation(tz); lerr == nil {
				loc = l
			}
		}
	}

	dtstart, err := ev.DateTimeStart(loc)
	if err != nil {
		return EventInstance{}, fmt.Errorf("override DTSTART: %w", err)
	}
	dtend, err := ev.DateTimeEnd(loc)
	if err != nil {
		dtend = dtstart
	}

	inst := EventInstance{
		Event:                master,
		InstanceStartUnix:    dtstart.Unix(),
		InstanceEndUnix:      dtend.Unix(),
		IsRecurrenceOverride: true,
	}
	if v := propText(&ev, ical.PropSummary); v != "" {
		inst.Summary = v
	}
	if v := propText(&ev, ical.PropDescription); v != "" {
		inst.Description = v
	}
	if v := propText(&ev, ical.PropLocation); v != "" {
		inst.Location = v
	}
	return inst, nil
}
