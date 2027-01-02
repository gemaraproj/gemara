// SPDX-License-Identifier: Apache-2.0

package schema_test

import (
	"fmt"
	"math/rand"
	"regexp"
	"strings"
	"testing"
	"time"

	"cuelang.org/go/cue"
	cueerrors "cuelang.org/go/cue/errors"
)

// endBeforeStartMessage is the text of the error the schema raises when an
// end is earlier than its start.
const endBeforeStartMessage = "is earlier than start"

// timeOrderCases are start/end pairs run through every definition that
// records both. Each is compared as an instant, so several of them are pairs a
// plain string comparison would get wrong; those say so in their name.
var timeOrderCases = []struct {
	name       string
	start, end string
	wantValid  bool
}{
	{"same string", "2025-08-22T16:02:00Z", "2025-08-22T16:02:00Z", true},
	{"one second later", "2025-08-22T16:02:00Z", "2025-08-22T16:02:01Z", true},
	{"one second earlier", "2025-08-22T16:02:01Z", "2025-08-22T16:02:00Z", false},
	{"a year earlier", "2025-08-22T16:02:00Z", "2024-08-22T16:02:00Z", false},

	// Fractional seconds: "." sorts before "Z", so a string comparison
	// orders a whole second after any fraction of it.
	{"fractional end, text trap", "2025-08-22T16:02:00Z", "2025-08-22T16:02:00.5Z", true},
	{"fractional start, text trap", "2025-08-22T16:02:00.5Z", "2025-08-22T16:02:00Z", false},
	{"one nanosecond later", "2025-08-22T16:02:00.000000001Z", "2025-08-22T16:02:00.000000002Z", true},
	{"one nanosecond earlier", "2025-08-22T16:02:00.000000002Z", "2025-08-22T16:02:00.000000001Z", false},
	{"same instant, different precision", "2025-08-22T16:02:00.5Z", "2025-08-22T16:02:00.500000000Z", true},
	{"same instant, trailing zero", "2025-08-22T16:02:00.50Z", "2025-08-22T16:02:00.5Z", true},

	// Offsets: the wall-clock text and the instant can order differently.
	{"same instant, different offsets", "2025-08-22T16:02:00Z", "2025-08-22T11:02:00-05:00", true},
	{"minus zero offset equals UTC", "2025-08-22T16:02:00-00:00", "2025-08-22T16:02:00Z", true},
	{"offset start, text trap", "2025-08-22T18:02:00+02:00", "2025-08-22T16:30:00Z", true},
	{"offset end, text trap", "2025-08-22T16:02:00Z", "2025-08-22T17:00:00+02:00", false},
	{"half-hour offset, text trap", "2025-08-22T16:05:00Z", "2025-08-22T18:05:00+02:30", false},
	{"both offset, end later", "2025-08-22T09:00:00+05:00", "2025-08-22T01:00:00-04:00", true},

	// Calendar boundaries.
	{"day boundary", "2025-08-22T23:59:59.999999999Z", "2025-08-23T00:00:00Z", true},
	{"year boundary", "2025-12-31T23:59:59Z", "2026-01-01T00:00:00Z", true},
	{"across the date line, later", "2026-01-01T00:30:00+14:00", "2025-12-31T11:00:00-12:00", true},
	{"across the date line, earlier", "2025-12-31T11:00:00-12:00", "2026-01-01T00:30:00+14:00", false},
	{"leap day, earlier once offset applied", "2028-02-29T12:00:00Z", "2028-03-01T00:00:00+13:00", false},

	// More fractional digits than a nanosecond holds: a parsed time would
	// truncate both of these to the same instant.
	{"ten fractional digits, earlier", "2025-08-22T16:02:00.0000000002Z", "2025-08-22T16:02:00.0000000001Z", false},
	{"ten fractional digits, later", "2025-08-22T16:02:00.0000000001Z", "2025-08-22T16:02:00.0000000002Z", true},
	{"thirteen fractional digits after a whole second", "2025-08-22T16:02:00.0000000000001Z", "2025-08-22T16:02:00Z", false},
	{"comma before the fraction", "2025-08-22T16:02:00,5Z", "2025-08-22T16:02:00.4Z", false},

	// Offsets that carry an instant past the years #Datetime can write.
	{"offset carries end past year 9999, later", "9999-12-31T23:00:00Z", "9999-12-31T23:59:59-01:00", true},
	{"offset carries start past year 9999, earlier", "9999-12-31T23:59:59-01:00", "9999-12-31T23:30:00Z", false},
	{"offset carries end before year 0000, earlier", "0000-01-01T00:30:00Z", "0000-01-01T00:30:00+01:00", false},
	{"offset carries start before year 0000, later", "0000-01-01T00:30:00+01:00", "0000-01-01T00:30:00Z", true},
	{"leap day in year 0000", "0000-02-29T12:00:00Z", "0000-03-01T00:00:00Z", true},
	{"twenty-four hour offset", "2025-08-22T00:00:00+24:00", "2025-08-20T23:59:59Z", false},

	// #Datetime accepts a one-digit hour, which sorts after "10" as text.
	{"one-digit hours, earlier", "2025-08-22T9:00:00Z", "2025-08-22T8:00:00Z", false},
	{"two-digit hours, earlier", "2025-08-22T09:00:00Z", "2025-08-22T08:00:00Z", false},
	{"one-digit start hour, later", "2025-08-22T9:00:00Z", "2025-08-22T10:00:00Z", true},
	{"one-digit end hour, earlier", "2025-08-22T10:00:00Z", "2025-08-22T9:30:00+00:00", false},
}

// timeOrderDocuments builds, for one start/end pair, a minimal valid value of
// each definition that records a start and an end.
func timeOrderDocuments(start, end string) map[string]map[string]any {
	return map[string]map[string]any{
		"#AssessmentLog": {
			"requirement":   map[string]any{"reference-id": "OSPS-B", "entry-id": "OSPS-AC-01.01"},
			"description":   "Verify that multi-factor authentication is required.",
			"result":        "Passed",
			"message":       "Multi-factor authentication is required",
			"applicability": []any{"Maturity Level 1"},
			"steps":         []any{"example.com/steps.orgRequiresMFA"},
			"start":         start,
			"end":           end,
		},
		"#ActionResult": {
			"disposition": "Enforced",
			"method":      map[string]any{"reference-id": "security-policy", "entry-id": "EM-GATE-01"},
			"start":       start,
			"end":         end,
			"steps":       []any{"example.com/enforcement/gate.BlockMerge"},
			"justification": map[string]any{
				"assessments": []any{map[string]any{
					"result": "Failed",
					"log":    map[string]any{"reference-id": "eval-log", "entry-id": "OSPS-DO-01.01"},
				}},
			},
		},
		"#ImplementationDetails": {
			"start": start,
			"end":   end,
			"notes": "Phase 1 rollout",
		},
	}
}

// TestEndNotBeforeStart checks that every definition recording a start and an
// end accepts an end at or after the start and rejects an earlier one, with
// the error that names the rule, comparing the two as instants.
func TestEndNotBeforeStart(t *testing.T) {
	for _, tc := range timeOrderCases {
		for def, doc := range timeOrderDocuments(tc.start, tc.end) {
			t.Run(def+"/"+tc.name, func(t *testing.T) {
				schema := schemaValue.LookupPath(cue.ParsePath(def))
				if err := schema.Err(); err != nil {
					t.Fatalf("lookup %s: %v", def, err)
				}
				err := schema.Unify(schemaCtx.Encode(doc)).Validate(cue.Concrete(true))
				if tc.wantValid {
					if err != nil {
						t.Fatalf("start %s, end %s: want valid, got %v", tc.start, tc.end, cueerrors.Details(err, nil))
					}
					return
				}
				if err == nil {
					t.Fatalf("start %s, end %s: want an error, the end is earlier than the start", tc.start, tc.end)
				}
				if details := cueerrors.Details(err, nil); !strings.Contains(details, endBeforeStartMessage) {
					t.Fatalf("start %s, end %s: want an error containing %q, got %v", tc.start, tc.end, endBeforeStartMessage, details)
				}
			})
		}
	}
}

// TestEndNotBeforeStartNeedsBoth checks that the rule only applies when both
// times are recorded: an assessment log may record either alone.
func TestEndNotBeforeStartNeedsBoth(t *testing.T) {
	schema := schemaValue.LookupPath(cue.ParsePath("#AssessmentLog"))
	for _, missing := range []string{"start", "end"} {
		t.Run("without "+missing, func(t *testing.T) {
			doc := timeOrderDocuments("2025-08-22T16:02:00Z", "2024-08-22T16:02:00Z")["#AssessmentLog"]
			delete(doc, missing)
			if err := schema.Unify(schemaCtx.Encode(doc)).Validate(cue.Concrete(true)); err != nil {
				t.Fatalf("want valid without %s, got %v", missing, cueerrors.Details(err, nil))
			}
		})
	}
}

// TestInvalidDatetimeIsNotOrdered checks that a start or end naming a date or
// time that does not exist is reported only as an invalid #Datetime. The order
// check reads the text with a pattern, which a value such as month 13 matches,
// so it must not add an ordering error on top of the #Datetime one.
func TestInvalidDatetimeIsNotOrdered(t *testing.T) {
	const earlier = "2025-01-01T00:00:00Z"
	invalid := []struct{ name, value string }{
		{"month 13", "2025-13-01T00:00:00Z"},
		{"February 31", "2025-02-31T00:00:00Z"},
		{"February 29 in a common year", "2025-02-29T00:00:00Z"},
		{"hour 25", "2025-08-22T25:00:00Z"},
		{"minute 60", "2025-08-22T16:60:00Z"},
	}
	for _, tc := range invalid {
		for _, side := range []string{"start", "end"} {
			// The invalid value is put on the side that would make the pair
			// reversed if it were read as the instant its digits suggest.
			start, end := tc.value, earlier
			if side == "end" {
				start, end = "2026-01-01T00:00:00Z", tc.value
			}
			for def, doc := range timeOrderDocuments(start, end) {
				t.Run(def+"/"+tc.name+" as "+side, func(t *testing.T) {
					err := schemaValue.LookupPath(cue.ParsePath(def)).Unify(schemaCtx.Encode(doc)).Validate(cue.Concrete(true))
					if err == nil {
						t.Fatalf("start %s, end %s: want a #Datetime error, got none", start, end)
					}
					details := cueerrors.Details(err, nil)
					if !strings.Contains(details, tc.value) || !strings.Contains(details, "time.Format") {
						t.Fatalf("start %s, end %s: want a #Datetime error for %s, got %v", start, end, tc.value, details)
					}
					if strings.Contains(details, endBeforeStartMessage) {
						t.Fatalf("start %s, end %s: want only the #Datetime error, got an ordering error too: %v", start, end, details)
					}
				})
			}
		}
	}
}

// datetimeParts splits a #Datetime into the text before any fractional second
// and the fractional digits; it accepts the same forms the schema does.
var datetimeParts = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2}T\d{1,2}:\d{2}:\d{2})(?:[.,](\d+))?(Z|[+-]\d{2}:\d{2})$`)

// goOrder reports whether end is not earlier than start, worked out with
// Go's time package for the whole seconds, which handles an instant an offset
// carries past year 9999 or before year 0000, and by comparing the fractional
// digits as decimals, which have no nanosecond limit.
func goOrder(t *testing.T, start, end string) bool {
	t.Helper()
	parse := func(v string) (int64, string) {
		m := datetimeParts.FindStringSubmatch(v)
		if m == nil {
			t.Fatalf("generated %q, which is not a #Datetime", v)
		}
		whole, err := time.Parse(time.RFC3339, m[1]+m[3])
		if err != nil {
			t.Fatalf("parse %q: %v", v, err)
		}
		return whole.Unix(), strings.TrimRight(m[2], "0")
	}
	ss, sf := parse(start)
	es, ef := parse(end)
	if es != ss {
		return es > ss
	}
	return ef >= sf
}

// randomDatetime writes instant in a random offset, with a random number of
// fractional digits beyond the nanoseconds it holds and either separator.
// It returns "" when the offset moves the text outside years 0000 to 9999,
// which #Datetime cannot write.
func randomDatetime(r *rand.Rand, instant time.Time, extraDigits string) string {
	offsetMinutes := 0
	if r.Intn(4) > 0 {
		offsetMinutes = r.Intn(2*24*60+1) - 24*60
	}
	local := instant.In(time.FixedZone("", offsetMinutes*60))
	if local.Year() < 0 || local.Year() > 9999 {
		return ""
	}
	hour := fmt.Sprintf("%02d", local.Hour())
	if r.Intn(4) == 0 {
		hour = fmt.Sprint(local.Hour())
	}
	text := fmt.Sprintf("%04d-%02d-%02dT%s:%02d:%02d", local.Year(), local.Month(), local.Day(), hour, local.Minute(), local.Second())
	if fraction := strings.TrimRight(fmt.Sprintf("%09d", local.Nanosecond())+extraDigits, "0"); fraction != "" || r.Intn(4) == 0 {
		separator := "."
		if r.Intn(8) == 0 {
			separator = ","
		}
		text += separator + fraction + strings.Repeat("0", r.Intn(3))
		if fraction == "" {
			text = strings.TrimSuffix(text, separator) + separator + "0"
		}
	}
	if offsetMinutes == 0 && r.Intn(2) == 0 {
		return text + "Z"
	}
	sign, abs := "+", offsetMinutes
	if abs < 0 {
		sign, abs = "-", -abs
	}
	return fmt.Sprintf("%s%s%02d:%02d", text, sign, abs/60, abs%60)
}

// TestEndNotBeforeStartMatchesGo compares the schema's verdict with goOrder for
// random pairs of nearby instants, written in random offsets and precisions,
// across the whole range of years, including the first and last.
func TestEndNotBeforeStartMatchesGo(t *testing.T) {
	schema := schemaValue.LookupPath(cue.ParsePath("#ImplementationDetails"))
	first := time.Date(0, 1, 1, 0, 0, 0, 0, time.UTC)
	last := time.Date(9999, 12, 31, 23, 59, 59, 999999999, time.UTC)
	deltas := []time.Duration{0, time.Nanosecond, time.Second, time.Minute, time.Hour, 24 * time.Hour}
	digits := func(r *rand.Rand) string {
		if r.Intn(3) > 0 {
			return ""
		}
		return fmt.Sprint(r.Intn(10000))
	}
	checked, earlier := 0, 0
	for seed := int64(1); seed <= 400; seed++ {
		r := rand.New(rand.NewSource(seed))
		var base time.Time
		switch r.Intn(4) {
		case 0:
			base = first.Add(time.Duration(r.Int63n(int64(48 * time.Hour))))
		case 1:
			base = last.Add(-time.Duration(r.Int63n(int64(48 * time.Hour))))
		default:
			base = time.Unix(r.Int63n(253402300800+62167219200)-62167219200, r.Int63n(1e9)).UTC()
		}
		other := base.Add(deltas[r.Intn(len(deltas))] * time.Duration(r.Intn(3)-1))
		start := randomDatetime(r, base, digits(r))
		end := randomDatetime(r, other, digits(r))
		if start == "" || end == "" {
			continue
		}
		want := goOrder(t, start, end)
		if !want {
			earlier++
		}
		t.Run(fmt.Sprintf("seed %d", seed), func(t *testing.T) {
			doc := map[string]any{"start": start, "end": end, "notes": "random pair"}
			err := schema.Unify(schemaCtx.Encode(doc)).Validate(cue.Concrete(true))
			if want && err != nil {
				t.Fatalf("start %s, end %s: end is not earlier, but the schema rejects it: %v", start, end, cueerrors.Details(err, nil))
			}
			if !want && (err == nil || !strings.Contains(cueerrors.Details(err, nil), endBeforeStartMessage)) {
				t.Fatalf("start %s, end %s: end is earlier, but the schema gives %v", start, end, err)
			}
		})
		checked++
	}
	if checked < 300 {
		t.Fatalf("only %d of 400 random pairs could be written as a #Datetime", checked)
	}
	// Both outcomes must be well represented, or the comparison is barely tested.
	if earlier < 50 || checked-earlier < 50 {
		t.Fatalf("of %d pairs, %d have an earlier end; want at least 50 of each outcome", checked, earlier)
	}
	t.Logf("%d random pairs, %d with an earlier end", checked, earlier)
}

// datetimeLayout is the layout #Datetime gives time.Format, which checks a
// value by parsing it with Go's time package.
const datetimeLayout = "2006-01-02T15:04:05Z07:00"

// TestEveryDatetimeFormIsCompared writes each field of a timestamp at widths
// from one to three digits, and each separator and offset form, and checks
// that every variant #Datetime accepts is read by the ordering rule: paired as
// a start with an end in year 0000, it must be rejected as earlier. A form the
// rule's pattern did not read would be skipped, and the pair accepted.
func TestEveryDatetimeFormIsCompared(t *testing.T) {
	fields := []struct{ name, value string }{
		{"year", "2025"}, {"month", "08"}, {"day", "22"},
		{"hour", "06"}, {"minute", "07"}, {"second", "09"},
	}
	widths := func(two string) []string {
		n := strings.TrimLeft(two, "0")
		return []string{n, "0" + n, "00" + n, two}
	}
	write := func(parts map[string]string, fraction, zone string) string {
		return parts["year"] + "-" + parts["month"] + "-" + parts["day"] + "T" +
			parts["hour"] + ":" + parts["minute"] + ":" + parts["second"] + fraction + zone
	}
	var variants []string
	for _, f := range fields {
		for _, w := range widths(f.value) {
			parts := map[string]string{}
			for _, g := range fields {
				parts[g.name] = g.value
			}
			parts[f.name] = w
			variants = append(variants, write(parts, "", "Z"))
		}
	}
	base := map[string]string{"year": "2025", "month": "08", "day": "22", "hour": "06", "minute": "07", "second": "09"}
	for _, fraction := range []string{"", ".5", ",5", ".", ".0000000000005", ".50"} {
		for _, zone := range []string{"Z", "z", "+01:30", "-01:30", "+1:30", "+01:3", "+0130", "+24:00", "-00:00"} {
			variants = append(variants, write(base, fraction, zone))
		}
	}
	base["hour"] = "6"
	variants = append(variants, write(base, ".5", "+01:30"), write(base, ",25", "-11:00"))

	schema := schemaValue.LookupPath(cue.ParsePath("#ImplementationDetails"))
	accepted, seen := 0, map[string]bool{}
	for _, v := range variants {
		if seen[v] {
			continue
		}
		seen[v] = true
		if _, err := time.ParseInLocation(datetimeLayout, v, time.UTC); err != nil {
			continue
		}
		accepted++
		t.Run(v, func(t *testing.T) {
			doc := map[string]any{"start": v, "end": "0000-01-01T00:00:00Z", "notes": "every form"}
			err := schema.Unify(schemaCtx.Encode(doc)).Validate(cue.Concrete(true))
			if err == nil || !strings.Contains(cueerrors.Details(err, nil), endBeforeStartMessage) {
				t.Fatalf("#Datetime accepts %q, but the rule did not compare it: %v", v, err)
			}
		})
	}
	if accepted < 20 {
		t.Fatalf("only %d of %d variants are #Datetime values; the generator no longer exercises the pattern", accepted, len(variants))
	}
}
