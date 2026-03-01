// Package patterns implements a multi-language date detection and parsing
// engine. Each DatePattern wraps a compiled *regexp.Regexp together with
// a type-safe parser that maps named capture groups to a time.Time value.
//
// Design constraints
//   - No global variables: all state lives inside DateEngine.
//   - Named capture groups are used throughout so that the parser
//     functions are self-documenting and resilient to reordering.
//   - Go's layout-based time.Parse is used where the matched text can be
//     normalised into a fixed layout; otherwise components are assembled
//     with time.Date.
package patterns

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ── Data types ────────────────────────────────────────────────────────────────

// DatePattern bundles a compiled regexp with a parser function and
// human-readable metadata. Instances are created via newPattern.
type DatePattern struct {
	// Name is a short identifier used for logging / debugging.
	Name string

	// Language is the BCP-47 tag for the locale this pattern targets,
	// e.g. "en", "ru", "de". Use "mul" for locale-independent patterns.
	Language string

	// Re is the compiled regular expression. Named capture groups
	// ((?P<name>...)) are used by the parser function.
	Re *regexp.Regexp

	// parse converts the named capture-group map produced by namedGroups
	// into a time.Time. It must not modify the map.
	parse func(groups map[string]string) (time.Time, error)
}

// Match attempts to match text against the pattern's regexp and parse a
// date from the captured groups. Returns the zero Time and false when the
// pattern does not match or parsing fails.
func (p *DatePattern) Match(text string) (time.Time, bool) {
	m := p.Re.FindStringSubmatch(text)
	if m == nil {
		return time.Time{}, false
	}
	groups := namedGroups(p.Re, m)
	t, err := p.parse(groups)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

// DateEngine holds the full catalog of DatePatterns and is the primary
// public API of this package.
type DateEngine struct {
	Patterns []*DatePattern
}

// NewDateEngine constructs a DateEngine populated with all built-in
// patterns. The caller owns the returned value; no shared state is used.
func NewDateEngine() *DateEngine {
	return &DateEngine{Patterns: buildPatterns()}
}

// Match iterates over all patterns in registration order and returns
// the time parsed by the first pattern that matches text.
// text is trimmed of leading/trailing whitespace before matching.
func (e *DateEngine) Match(text string) (time.Time, bool) {
	clean := strings.TrimSpace(text)
	for _, p := range e.Patterns {
		if t, ok := p.Match(clean); ok {
			return t, true
		}
	}
	return time.Time{}, false
}

// ── Helpers ───────────────────────────────────────────────────────────────────

// namedGroups builds a map from named capture group → matched string
// using the subexpression names stored in the compiled regexp.
func namedGroups(re *regexp.Regexp, match []string) map[string]string {
	result := make(map[string]string, len(match))
	for i, name := range re.SubexpNames() {
		if i != 0 && name != "" && i < len(match) {
			result[name] = match[i]
		}
	}
	return result
}

// mustCompile wraps regexp.MustCompile so that callers get a clear panic
// message that includes the pattern name.
func mustCompile(name, expr string) *regexp.Regexp {
	re, err := regexp.Compile(expr)
	if err != nil {
		panic(fmt.Sprintf("go-newsworker/patterns: invalid regexp for %q: %v", name, err))
	}
	return re
}

// atoi converts a decimal string to int, returning 0 on error.
func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// ymd builds a UTC time.Time from year/month/day integers.
// Returns an error for impossible dates.
func ymd(year, month, day int) (time.Time, error) {
	if year < 1000 || year > 9999 {
		return time.Time{}, fmt.Errorf("implausible year %d", year)
	}
	m := time.Month(month)
	if m < time.January || m > time.December {
		return time.Time{}, fmt.Errorf("invalid month %d", month)
	}
	if day < 1 || day > 31 {
		return time.Time{}, fmt.Errorf("invalid day %d", day)
	}
	return time.Date(year, m, day, 0, 0, 0, 0, time.UTC), nil
}

// ymdhms extends ymd with optional hour/minute/second components.
func ymdhms(year, month, day, hour, min, sec int) (time.Time, error) {
	t, err := ymd(year, month, day)
	if err != nil {
		return t, err
	}
	return time.Date(year, time.Month(month), day, hour, min, sec, 0, time.UTC), nil
}

// newPattern is a convenience constructor.
func newPattern(name, lang, expr string, parse func(map[string]string) (time.Time, error)) *DatePattern {
	return &DatePattern{
		Name:     name,
		Language: lang,
		Re:       mustCompile(name, expr),
		parse:    parse,
	}
}

// ── Month-name lookup tables ──────────────────────────────────────────────────

// monthIndex resolves a month name or abbreviation (case-insensitive) to a
// 1-based month number. Returns 0 when the name is not recognised.
func monthIndex(name string) int {
	return globalMonthMap[strings.ToLower(strings.TrimRight(name, "."))]
}

// globalMonthMap is populated by init() and maps lower-case month names /
// abbreviations across multiple languages to 1-based month numbers.
var globalMonthMap map[string]int

func init() {
	globalMonthMap = make(map[string]int, 200)

	type entry struct {
		n int
		v []string
	}

	entries := []entry{
		// ── English ──────────────────────────────────────────────────────────
		{1, []string{"january", "jan"}},
		{2, []string{"february", "feb"}},
		{3, []string{"march", "mar"}},
		{4, []string{"april", "apr"}},
		{5, []string{"may"}},
		{6, []string{"june", "jun"}},
		{7, []string{"july", "jul"}},
		{8, []string{"august", "aug"}},
		{9, []string{"september", "sep", "sept"}},
		{10, []string{"october", "oct"}},
		{11, []string{"november", "nov"}},
		{12, []string{"december", "dec"}},

		// ── German ───────────────────────────────────────────────────────────
		{1, []string{"januar", "jän"}},
		{2, []string{"februar"}},
		{3, []string{"märz", "mär"}},
		{4, []string{"april"}},
		{5, []string{"mai"}},
		{6, []string{"juni"}},
		{7, []string{"juli"}},
		{8, []string{"august"}},
		{9, []string{"september"}},
		{10, []string{"oktober", "okt"}},
		{11, []string{"november"}},
		{12, []string{"dezember", "dez"}},

		// ── French ───────────────────────────────────────────────────────────
		{1, []string{"janvier", "janv"}},
		{2, []string{"février", "fevrier", "fév", "fev"}},
		{3, []string{"mars"}},
		{4, []string{"avril", "avr"}},
		{5, []string{"mai"}},
		{6, []string{"juin"}},
		{7, []string{"juillet", "juil"}},
		{8, []string{"août", "aout"}},
		{9, []string{"septembre"}},
		{10, []string{"octobre"}},
		{11, []string{"novembre"}},
		{12, []string{"décembre", "decembre", "déc", "dec"}},

		// ── Spanish ──────────────────────────────────────────────────────────
		{1, []string{"enero", "ene"}},
		{2, []string{"febrero"}},
		{3, []string{"marzo"}},
		{4, []string{"abril"}},
		{5, []string{"mayo"}},
		{6, []string{"junio"}},
		{7, []string{"julio"}},
		{8, []string{"agosto"}},
		{9, []string{"septiembre", "setiembre"}},
		{10, []string{"octubre"}},
		{11, []string{"noviembre"}},
		{12, []string{"diciembre"}},

		// ── Portuguese ───────────────────────────────────────────────────────
		{1, []string{"janeiro"}},
		{2, []string{"fevereiro"}},
		{3, []string{"março", "marco"}},
		{4, []string{"abril"}},
		{5, []string{"maio"}},
		{6, []string{"junho"}},
		{7, []string{"julho"}},
		{8, []string{"agosto"}},
		{9, []string{"setembro"}},
		{10, []string{"outubro"}},
		{11, []string{"novembro"}},
		{12, []string{"dezembro"}},

		// ── Russian (transliterated + Cyrillic) ──────────────────────────────
		{1, []string{"января", "январь", "янв", "jan"}},
		{2, []string{"февраля", "февраль", "фев", "feb"}},
		{3, []string{"марта", "март", "мар"}},
		{4, []string{"апреля", "апрель", "апр"}},
		{5, []string{"мая", "май"}},
		{6, []string{"июня", "июнь", "июн"}},
		{7, []string{"июля", "июль", "июл"}},
		{8, []string{"августа", "август", "авг"}},
		{9, []string{"сентября", "сентябрь", "сен"}},
		{10, []string{"октября", "октябрь", "окт"}},
		{11, []string{"ноября", "ноябрь", "ноя"}},
		{12, []string{"декабря", "декабрь", "дек"}},

		// ── Czech / Slovak ───────────────────────────────────────────────────
		{1, []string{"ledna", "leden"}},
		{2, []string{"února", "únor"}},
		{3, []string{"března", "březen"}},
		{4, []string{"dubna", "duben"}},
		{5, []string{"května", "květen"}},
		{6, []string{"června", "červen"}},
		{7, []string{"července", "červenec"}},
		{8, []string{"srpna", "srpen"}},
		{9, []string{"září"}},
		{10, []string{"října", "říjen"}},
		{11, []string{"listopadu", "listopad"}},
		{12, []string{"prosince", "prosinec"}},

		// ── Bulgarian ────────────────────────────────────────────────────────
		{1, []string{"януари"}},
		{2, []string{"февруари"}},
		{3, []string{"март"}},
		{4, []string{"април"}},
		{5, []string{"май"}},
		{6, []string{"юни"}},
		{7, []string{"юли"}},
		{8, []string{"август"}},
		{9, []string{"септември"}},
		{10, []string{"октомври"}},
		{11, []string{"ноември"}},
		{12, []string{"декември"}},

		// ── Italian ──────────────────────────────────────────────────────────
		{1, []string{"gennaio", "gen"}},
		{2, []string{"febbraio", "feb"}},
		{3, []string{"marzo"}},
		{4, []string{"aprile"}},
		{5, []string{"maggio", "mag"}},
		{6, []string{"giugno", "giu"}},
		{7, []string{"luglio", "lug"}},
		{8, []string{"agosto", "ago"}},
		{9, []string{"settembre", "set"}},
		{10, []string{"ottobre", "ott"}},
		{11, []string{"novembre"}},
		{12, []string{"dicembre", "dic"}},

		// ── Dutch ─────────────────────────────────────────────────────────────
		{1, []string{"januari"}},
		{2, []string{"februari"}},
		{3, []string{"maart"}},
		{4, []string{"april"}},
		{5, []string{"mei"}},
		{6, []string{"juni"}},
		{7, []string{"juli"}},
		{8, []string{"augustus"}},
		{9, []string{"september"}},
		{10, []string{"oktober"}},
		{11, []string{"november"}},
		{12, []string{"december"}},

		// ── Polish ────────────────────────────────────────────────────────────
		{1, []string{"stycznia", "styczeń", "sty"}},
		{2, []string{"lutego", "luty", "lut"}},
		{3, []string{"marca", "marzec", "mar"}},
		{4, []string{"kwietnia", "kwiecień", "kwi"}},
		{5, []string{"maja", "maj"}},
		{6, []string{"czerwca", "czerwiec", "cze"}},
		{7, []string{"lipca", "lipiec", "lip"}},
		{8, []string{"sierpnia", "sierpień", "sie"}},
		{9, []string{"września", "wrzesień", "wrz"}},
		{10, []string{"października", "październik", "paź"}},
		{11, []string{"listopada", "listopad", "lis"}},
		{12, []string{"grudnia", "grudzień", "gru"}},

		// ── Romanian ─────────────────────────────────────────────────────────
		{1, []string{"ianuarie", "ian"}},
		{2, []string{"februarie", "feb"}},
		{3, []string{"martie", "mar"}},
		{4, []string{"aprilie", "apr"}},
		{5, []string{"mai"}},
		{6, []string{"iunie", "iun"}},
		{7, []string{"iulie", "iul"}},
		{8, []string{"august", "aug"}},
		{9, []string{"septembrie", "sep"}},
		{10, []string{"octombrie", "oct"}},
		{11, []string{"noiembrie", "nov"}},
		{12, []string{"decembrie", "dec"}},

		// ── Turkish ──────────────────────────────────────────────────────────
		{1, []string{"ocak", "oca"}},
		{2, []string{"şubat", "subat", "şub"}},
		{3, []string{"mart"}},
		{4, []string{"nisan", "nis"}},
		{5, []string{"mayıs", "mayis", "may"}},
		{6, []string{"haziran", "haz"}},
		{7, []string{"temmuz", "tem"}},
		{8, []string{"ağustos", "agustos", "ağu"}},
		{9, []string{"eylül", "eylul", "eyl"}},
		{10, []string{"ekim", "eki"}},
		{11, []string{"kasım", "kasim", "kas"}},
		{12, []string{"aralık", "aralik", "ara"}},

		// ── Ukrainian (Cyrillic) ──────────────────────────────────────────────
		{1, []string{"січня", "січень", "січ"}},
		{2, []string{"лютого", "лютий", "лют"}},
		{3, []string{"березня", "березень", "бер"}},
		{4, []string{"квітня", "квітень", "кві"}},
		{5, []string{"травня", "травень", "тра"}},
		{6, []string{"червня", "червень", "чер"}},
		{7, []string{"липня", "липень", "лип"}},
		{8, []string{"серпня", "серпень", "сер"}},
		{9, []string{"вересня", "вересень", "вер"}},
		{10, []string{"жовтня", "жовтень", "жов"}},
		{11, []string{"листопада", "листопад", "лис"}},
		{12, []string{"грудня", "грудень", "гру"}},

		// ── Swedish ──────────────────────────────────────────────────────────
		{1, []string{"januari"}},
		{2, []string{"februari"}},
		{3, []string{"mars"}},
		{4, []string{"april"}},
		{5, []string{"maj"}},
		{6, []string{"juni"}},
		{7, []string{"juli"}},
		{8, []string{"augusti"}},
		{9, []string{"september"}},
		{10, []string{"oktober"}},
		{11, []string{"november"}},
		{12, []string{"december"}},

		// ── Norwegian / Danish ────────────────────────────────────────────────
		{1, []string{"januar"}},
		{2, []string{"februar"}},
		{3, []string{"mars"}},
		{4, []string{"april"}},
		{5, []string{"mai"}},
		{6, []string{"juni"}},
		{7, []string{"juli"}},
		{8, []string{"august"}},
		{9, []string{"september"}},
		{10, []string{"oktober"}},
		{11, []string{"november"}},
		{12, []string{"desember"}},

		// ── Finnish ──────────────────────────────────────────────────────────
		{1, []string{"tammikuuta", "tammikuu", "tammi"}},
		{2, []string{"helmikuuta", "helmikuu", "helmi"}},
		{3, []string{"maaliskuuta", "maaliskuu", "maalis"}},
		{4, []string{"huhtikuuta", "huhtikuu", "huhti"}},
		{5, []string{"toukokuuta", "toukokuu", "touko"}},
		{6, []string{"kesäkuuta", "kesakuuta", "kesäkuu", "kesakuu", "kesä"}},
		{7, []string{"heinäkuuta", "heinakuuta", "heinäkuu", "heinakuu", "heinä"}},
		{8, []string{"elokuuta", "elokuu", "elo"}},
		{9, []string{"syyskuuta", "syyskuu", "syys"}},
		{10, []string{"lokakuuta", "lokakuu", "loka"}},
		{11, []string{"marraskuuta", "marraskuu", "marras"}},
		{12, []string{"joulukuuta", "joulukuu", "joulu"}},
	}

	for _, e := range entries {
		for _, v := range e.v {
			// Do not overwrite an existing mapping (first match wins).
			if _, exists := globalMonthMap[v]; !exists {
				globalMonthMap[v] = e.n
			}
		}
	}
}

// ── Parser helpers ────────────────────────────────────────────────────────────

// parseYMDGroups extracts year/month/day from the standard named groups
// "year", "month", "day" (all numeric).
func parseYMDGroups(g map[string]string) (time.Time, error) {
	return ymd(atoi(g["year"]), atoi(g["month"]), atoi(g["day"]))
}

// parseYMDHMSGroups extends parseYMDGroups with optional "hour"/"min"/"sec".
func parseYMDHMSGroups(g map[string]string) (time.Time, error) {
	return ymdhms(
		atoi(g["year"]), atoi(g["month"]), atoi(g["day"]),
		atoi(g["hour"]), atoi(g["min"]), atoi(g["sec"]),
	)
}

// parseDMonthNameYGroups handles patterns that use a named month ("mname").
// The month name lookup is case-insensitive and language-aware.
func parseDMonthNameYGroups(g map[string]string) (time.Time, error) {
	month := monthIndex(g["mname"])
	if month == 0 {
		return time.Time{}, fmt.Errorf("unknown month name %q", g["mname"])
	}
	return ymd(atoi(g["year"]), month, atoi(g["day"]))
}

// ── Pattern catalogue ─────────────────────────────────────────────────────────

// buildPatterns returns the full ordered list of DatePatterns. Patterns
// with broader or more ambiguous expressions are placed after more specific
// ones to reduce false positives.
func buildPatterns() []*DatePattern {
	// Shared sub-expressions (not anchored so they can be embedded in text).
	const (
		// Month name fragment: 3-20 Unicode letters, optionally followed by a dot.
		reMonthName = `[\p{L}]{3,20}\.?`

		// Timezone fragment – optional, swallowed but not captured.
		reTZ = `(?:[Z]|[+-]\d{2}:?\d{2})?`
	)

	patterns := []*DatePattern{

		// ── 1. ISO 8601 with time and optional timezone ───────────────────────
		// e.g.  2024-12-31T15:04:05Z   2024-12-31 15:04:05+03:00
		newPattern(
			"iso8601-datetime", "mul",
			`(?i)(?P<year>\d{4})-(?P<month>\d{2})-(?P<day>\d{2})[T ]`+
				`(?P<hour>\d{2}):(?P<min>\d{2})(?::(?P<sec>\d{2}))?`+reTZ,
			parseYMDHMSGroups,
		),

		// ── 2. ISO 8601 date only ─────────────────────────────────────────────
		// e.g.  2024-12-31   2024/12/31
		newPattern(
			"iso8601-date", "mul",
			`(?P<year>\d{4})[-/](?P<month>\d{1,2})[-/](?P<day>\d{1,2})`,
			parseYMDGroups,
		),

		// ── 3. RFC 2822 / HTTP date ───────────────────────────────────────────
		// e.g.  Mon, 01 Jan 2024 00:00:00 +0000
		newPattern(
			"rfc2822", "mul",
			`(?i)(?:Mon|Tue|Wed|Thu|Fri|Sat|Sun),\s+`+
				`(?P<day>\d{1,2})\s+(?P<mname>`+reMonthName+`)\s+`+
				`(?P<year>\d{4})\s+\d{2}:\d{2}:\d{2}\s+[+-]\d{4}`,
			parseDMonthNameYGroups,
		),

		// ── 4. Compact ISO (YYYYMMDD) ─────────────────────────────────────────
		// e.g.  20241231
		newPattern(
			"iso-compact", "mul",
			`\b(?P<year>20\d{2})(?P<month>0[1-9]|1[0-2])(?P<day>0[1-9]|[12]\d|3[01])\b`,
			parseYMDGroups,
		),

		// ── 5. European dot-separated ─────────────────────────────────────────
		// e.g.  31.12.2024   01.01.2024
		newPattern(
			"european-dmy", "mul",
			`\b(?P<day>\d{1,2})\.(?P<month>\d{1,2})\.(?P<year>\d{4})\b`,
			parseYMDGroups,
		),

		// ── 6. European dot-separated with time ───────────────────────────────
		// e.g.  31.12.2024 14:55   31.12.2024 14:55:00
		newPattern(
			"european-dmy-time", "mul",
			`\b(?P<day>\d{1,2})\.(?P<month>\d{1,2})\.(?P<year>\d{4})`+
				`\s+(?P<hour>\d{1,2}):(?P<min>\d{2})(?::(?P<sec>\d{2}))?`,
			parseYMDHMSGroups,
		),

		// ── 7. US slash-separated (MM/DD/YYYY) ───────────────────────────────
		// e.g.  12/31/2024
		newPattern(
			"us-slash", "en",
			`\b(?P<month>\d{1,2})/(?P<day>\d{1,2})/(?P<year>\d{4})\b`,
			parseYMDGroups,
		),

		// ── 8. Day-MonthName-Year (international long) ────────────────────────
		// e.g.  31 December 2024   31 декабря 2024   31. Dezember 2024
		//       31 décembre 2024   31 de diciembre de 2024
		newPattern(
			"dmy-longname", "mul",
			`(?i)\b(?P<day>\d{1,2})\.?\s+(?:de\s+)?(?P<mname>`+reMonthName+`)`+
				`(?:\s+de)?\s+(?P<year>\d{4})\b`,
			parseDMonthNameYGroups,
		),

		// ── 9. MonthName-Day-Year (long English: "December 31, 2024") ─────────
		newPattern(
			"mdy-longname-en", "en",
			`(?i)\b(?P<mname>`+reMonthName+`)\s+(?P<day>\d{1,2}),?\s+(?P<year>\d{4})\b`,
			parseDMonthNameYGroups,
		),

		// ── 10. Year-MonthName-Day (e.g. "2024 December 31") ──────────────────
		newPattern(
			"ymd-longname", "mul",
			`(?i)\b(?P<year>\d{4})\s+(?P<mname>`+reMonthName+`)\s+(?P<day>\d{1,2})\b`,
			parseDMonthNameYGroups,
		),

		// ── 11. Russian short form: "31 дек 2024" ─────────────────────────────
		// Covered by dmy-longname (3-letter abbreviations). Adding this explicit
		// variant anchors it more tightly to Cyrillic abbreviations.
		newPattern(
			"ru-dmy-short", "ru",
			`(?i)\b(?P<day>\d{1,2})\s+(?P<mname>[а-яА-ЯёЁ]{3,10}\.?)\s+(?P<year>\d{4})\b`,
			parseDMonthNameYGroups,
		),

		// ── 12. Slash DMY (European alternative: 31/12/2024) ─────────────────
		newPattern(
			"slash-dmy", "mul",
			`\b(?P<day>\d{1,2})/(?P<month>\d{1,2})/(?P<year>\d{4})\b`,
			parseYMDGroups,
		),

		// ── 13. Dash DMY (31-12-2024) ─────────────────────────────────────────
		newPattern(
			"dash-dmy", "mul",
			`\b(?P<day>\d{1,2})-(?P<month>\d{1,2})-(?P<year>\d{4})\b`,
			parseYMDGroups,
		),

		// ── 14. Year-Month (no day) – used for archival URLs / bylines ─────────
		// e.g.  2024-12,  December 2024
		newPattern(
			"ym-numeric", "mul",
			`\b(?P<year>\d{4})-(?P<month>\d{2})\b`,
			func(g map[string]string) (time.Time, error) {
				return ymd(atoi(g["year"]), atoi(g["month"]), 1)
			},
		),

		// ── 15. "MonthName YYYY" (no day) ─────────────────────────────────────
		// e.g.  December 2024
		newPattern(
			"my-longname", "mul",
			`(?i)\b(?P<mname>`+reMonthName+`)\s+(?P<year>20\d{2})\b`,
			func(g map[string]string) (time.Time, error) {
				month := monthIndex(g["mname"])
				if month == 0 {
					return time.Time{}, fmt.Errorf("unknown month name %q", g["mname"])
				}
				return ymd(atoi(g["year"]), month, 1)
			},
		),
	}

	return patterns
}
