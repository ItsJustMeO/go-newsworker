package patterns_test

import (
	"testing"
	"time"

	"github.com/ItsJustMeO/go-newsworker/pkg/patterns"
)

// ymd is a helper that builds the expected time.Time in UTC.
func ymd(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func TestDateEngine_Match(t *testing.T) {
	engine := patterns.NewDateEngine()

	tests := []struct {
		name      string
		input     string
		wantTime  time.Time
		wantMatch bool
	}{
		// ── ISO 8601 ──────────────────────────────────────────────────────────
		{"iso-date-dash", "2024-12-31", ymd(2024, 12, 31), true},
		{"iso-date-slash", "2024/12/31", ymd(2024, 12, 31), true},
		{"iso-datetime-Z", "2024-12-31T15:04:05Z", ymd(2024, 12, 31), true},
		{"iso-datetime-space", "2024-12-31 15:04:05", ymd(2024, 12, 31), true},
		{"iso-datetime-offset", "2024-12-31T15:04:05+03:00", ymd(2024, 12, 31), true},
		{"iso-compact", "20241231", ymd(2024, 12, 31), true},

		// ── European dot-separated ────────────────────────────────────────────
		{"european-dmy", "31.12.2024", ymd(2024, 12, 31), true},
		{"european-dmy-time", "31.12.2024 14:55", ymd(2024, 12, 31), true},
		{"european-single-digit", "1.1.2024", ymd(2024, 1, 1), true},

		// ── US slash ──────────────────────────────────────────────────────────
		{"us-slash", "12/31/2024", ymd(2024, 12, 31), true},
		{"us-slash-single", "1/5/2024", ymd(2024, 1, 5), true},

		// ── RFC 2822 ──────────────────────────────────────────────────────────
		{"rfc2822", "Mon, 01 Jan 2024 00:00:00 +0000", ymd(2024, 1, 1), true},

		// ── Long English month names ──────────────────────────────────────────
		{"en-dmy-long", "31 December 2024", ymd(2024, 12, 31), true},
		{"en-mdy-long", "December 31, 2024", ymd(2024, 12, 31), true},
		{"en-mdy-no-comma", "December 31 2024", ymd(2024, 12, 31), true},
		{"en-dmy-short", "31 Dec 2024", ymd(2024, 12, 31), true},
		{"en-mdy-short", "Dec 31, 2024", ymd(2024, 12, 31), true},

		// ── Russian ───────────────────────────────────────────────────────────
		{"ru-dmy-full", "31 декабря 2024", ymd(2024, 12, 31), true},
		{"ru-dmy-abbr", "31 дек 2024", ymd(2024, 12, 31), true},
		{"ru-january", "1 января 2024", ymd(2024, 1, 1), true},

		// ── German ────────────────────────────────────────────────────────────
		{"de-dmy-long", "31. Dezember 2024", ymd(2024, 12, 31), true},
		{"de-dmy-short", "31. Dez. 2024", ymd(2024, 12, 31), true},
		{"de-januar", "1. Januar 2024", ymd(2024, 1, 1), true},

		// ── French ───────────────────────────────────────────────────────────
		{"fr-dmy-long", "31 décembre 2024", ymd(2024, 12, 31), true},
		{"fr-janvier", "1 janvier 2024", ymd(2024, 1, 1), true},

		// ── Spanish ──────────────────────────────────────────────────────────
		{"es-dmy-de", "31 de diciembre de 2024", ymd(2024, 12, 31), true},
		{"es-dmy-plain", "31 diciembre 2024", ymd(2024, 12, 31), true},

		// ── Italian ──────────────────────────────────────────────────────────
		{"it-dmy", "31 dicembre 2024", ymd(2024, 12, 31), true},
		{"it-gennaio", "1 gennaio 2024", ymd(2024, 1, 1), true},

		// ── Turkish ──────────────────────────────────────────────────────────
		{"tr-dmy", "31 aralık 2024", ymd(2024, 12, 31), true},
		{"tr-ocak", "1 ocak 2024", ymd(2024, 1, 1), true},

		// ── Polish ───────────────────────────────────────────────────────────
		{"pl-dmy", "31 grudnia 2024", ymd(2024, 12, 31), true},
		{"pl-stycznia", "1 stycznia 2024", ymd(2024, 1, 1), true},

		// ── Ukrainian ────────────────────────────────────────────────────────
		{"uk-dmy", "31 грудня 2024", ymd(2024, 12, 31), true},
		{"uk-sichnia", "1 січня 2024", ymd(2024, 1, 1), true},

		// ── Year-month only ───────────────────────────────────────────────────
		{"ym-numeric", "2024-12", ymd(2024, 12, 1), true},
		{"my-longname", "December 2024", ymd(2024, 12, 1), true},

		// ── Surrounding whitespace stripped ───────────────────────────────────
		{"whitespace", "  2024-12-31  ", ymd(2024, 12, 31), true},

		// ── Non-match cases ───────────────────────────────────────────────────
		{"empty", "", time.Time{}, false},
		{"no-digits", "no date here", time.Time{}, false},
		{"partial-garbage", "abc 12 def", time.Time{}, false},
		{"year-out-of-range", "0999-01-01", time.Time{}, false},
		{"invalid-month-13", "2024-13-01", time.Time{}, false},
		// "2024-01-32" is invalid as a full date, but ym-numeric partially
		// matches "2024-01" within the string — partial matching is intentional
		// for text-node scanning, so we expect a match for Jan 2024.
		{"invalid-day-32-partial", "2024-01-32", ymd(2024, 1, 1), true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := engine.Match(tc.input)
			if ok != tc.wantMatch {
				t.Fatalf("Match(%q) ok = %v, want %v", tc.input, ok, tc.wantMatch)
			}
			if !tc.wantMatch {
				return
			}
			// Compare year/month/day only (time-of-day may vary by pattern).
			gy, gm, gd := got.Date()
			wy, wm, wd := tc.wantTime.Date()
			if gy != wy || gm != wm || gd != wd {
				t.Errorf("Match(%q) = %v, want %v", tc.input, got.Format("2006-01-02"), tc.wantTime.Format("2006-01-02"))
			}
		})
	}
}

// TestDateEngine_NoPanic ensures no pattern causes a panic on adversarial input.
func TestDateEngine_NoPanic(t *testing.T) {
	engine := patterns.NewDateEngine()
	inputs := []string{
		"",
		string([]byte{0x00, 0x01, 0x02}),
		"9999-99-99",
		"99/99/9999",
		"99.99.9999",
	}
	for _, s := range inputs {
		t.Run(s, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("panic on input %q: %v", s, r)
				}
			}()
			engine.Match(s)
		})
	}
}
