package web

import (
	"strconv"
	"strings"
	"time"

	"github.com/UjjwolKayastha/lilami/api/locales"
)

// Kathmandu is the only timezone these dates mean anything in: a deadline is
// 5pm in Kathmandu whoever is reading.
var Kathmandu = mustLoad("Asia/Kathmandu")

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		// Falling back rather than refusing to start: a wrong timezone shows a
		// shifted hour, a dead process shows nothing at all.
		return time.FixedZone("+0545", 5*3600+45*60)
	}
	return loc
}

var monthsEN = []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}

// Date is a date as the notices write it: 12 Oct 2026.
func (p Page) Date(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	t = t.In(Kathmandu)
	return strconv.Itoa(t.Day()) + " " + monthsEN[int(t.Month())-1] + " " + strconv.Itoa(t.Year())
}

// DateTime adds the hour, which a submission deadline needs.
func (p Page) DateTime(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	local := t.In(Kathmandu)
	hour := local.Hour() % 12
	if hour == 0 {
		hour = 12
	}
	suffix := "am"
	if local.Hour() >= 12 {
		suffix = "pm"
	}
	return p.Date(t) + ", " + strconv.Itoa(hour) + ":" +
		pad2(local.Minute()) + " " + suffix
}

func pad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// NPR is the full figure, grouped the way readers here expect.
func (p Page) NPR(amount float64) string {
	return p.S("common.rs") + " " + locales.Group(int64(amount))
}

// NPRCompact is the figure a card shows: crore and lakh, because a column of
// nine-digit numbers is unreadable at a glance.
func (p Page) NPRCompact(amount float64) string {
	switch {
	case amount >= 1e7:
		return trimFloat(amount/1e7, 2) + " " + p.S("common.crore")
	case amount >= 1e5:
		return trimFloat(amount/1e5, 1) + " " + p.S("common.lakh")
	}
	return locales.Group(int64(amount))
}

// trimFloat writes at most places decimals, and none when the value is whole —
// "5 Cr" rather than "5.00 Cr".
func trimFloat(f float64, places int) string {
	s := strconv.FormatFloat(f, 'f', places, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
	}
	return s
}

// TypeLabel and StatusLabel read the translated names out of the dictionary.
func (p Page) TypeLabel(t string) string   { return p.S("common.types." + t) }
func (p Page) StatusLabel(s string) string { return p.S("common.statuses." + s) }

// The three small vocabularies a vehicle notice is written in. Stored as enum
// values so the same row prints "Diesel" or "डिजल" from one record — see the
// comment on vehicle_fuel in 0004.
//
// Each returns empty for an empty value rather than the dictionary path, so a
// fact with nothing in it is omitted instead of printing "common.fuel.".
func (p Page) FuelLabel(v string) string         { return p.enumLabel("common.fuel.", v) }
func (p Page) TransmissionLabel(v string) string { return p.enumLabel("common.transmission.", v) }
func (p Page) ConditionLabel(v string) string    { return p.enumLabel("common.condition.", v) }
func (p Page) KindLabel(v string) string         { return p.enumLabel("common.kinds.", v) }

func (p Page) enumLabel(prefix, v string) string {
	if v == "" {
		return ""
	}
	return p.S(prefix + v)
}

// Km and CC are figures with their unit attached, grouped the way every other
// number on these pages is. A six-digit odometer reading without separators is
// the one fact on a vehicle notice a reader is most likely to misread by a
// factor of ten.
func (p Page) Km(n int) string { return locales.Group(int64(n)) + " " + p.S("common.km") }
func (p Page) CC(n int) string { return locales.Group(int64(n)) + " " + p.S("common.cc") }

// DateOnly formats a bare calendar date, which is what Postgres sends for a
// `date` column: "2026-01-31".
//
// Not parsed as a timestamp, because it is not one. An insurance certificate
// expires on a day, and giving that day a time and a zone would shift it for
// anyone reading from the other side of midnight. The layout matches Date so a
// clearance date and a deadline are set the same way down a column.
func (p Page) DateOnly(iso string) string {
	t, err := time.Parse("2006-01-02", iso)
	if err != nil {
		// Whatever the database said, rendered as-is: a date this does not
		// recognise is better shown than silently dropped from the schedule.
		return iso
	}
	return strconv.Itoa(t.Day()) + " " + monthsEN[int(t.Month())-1] + " " + strconv.Itoa(t.Year())
}

// Countdown is what the card used to compute in the browser every second.
//
// Rendered once, on the server: a page that is otherwise static does not earn
// a JavaScript runtime for a clock, and the figure is only ever read to the
// nearest hour anyway.
func (p Page) Countdown(deadline time.Time) string {
	left := time.Until(deadline)
	if left <= 0 {
		return ""
	}
	days := int(left.Hours()) / 24
	hours := int(left.Hours()) % 24
	if days > 0 {
		return p.T("common.countdown.leftDH", "d", days, "h", hours)
	}
	return p.T("common.countdown.leftHM", "h", hours, "m", int(left.Minutes())%60)
}

// StatusTone is the stamp's colour, kept here so one status looks alike on
// every page that shows it.
//
// A single colour rather than a foreground/background pair: the stamp draws
// its own rule in currentColor, the way an inked impression is one colour on
// whatever paper it lands on.
func (p Page) StatusTone(status string) string {
	switch status {
	case "open":
		return "bg-accent-wash text-accent"
	case "upcoming":
		return "bg-warn-wash text-warn"
	case "sold":
		return "bg-surface-sunken text-content"
	case "cancelled":
		return "bg-bad-wash text-bad"
	default:
		return "bg-surface-sunken text-content-soft"
	}
}

// ConditionTone colours the chip a vehicle's condition is shown in.
//
// Beside StatusTone for the same reason that one exists: a reader scanning a
// page of lots should see "will not start" in the colour that means it
// everywhere else on this site. Running is the accent rather than a plain
// grey, because on a page of recovered vehicles it is the exception worth
// noticing.
func (p Page) ConditionTone(c string) string {
	switch c {
	case "running":
		return "bg-accent-wash text-accent"
	case "needs_repair":
		return "bg-warn-wash text-warn"
	case "not_running":
		return "bg-bad-wash text-bad"
	default:
		return "bg-surface-sunken text-content-soft"
	}
}

// TypeInitial is the single letter shown where a property has no photograph.
//
// Taken from the translated type name rather than the database value, so the
// Nepali edition shows a Devanagari letter instead of a Latin one standing in
// for a word the reader is not being shown.
func (p Page) TypeInitial(t string) string {
	for _, r := range p.TypeLabel(t) {
		return string(r)
	}
	return ""
}

// Monogram is the institution's initials, for the mark shown where it has not
// uploaded a logo.
//
// Most institutions on this portal never will, so the fallback is the common
// case and has to look deliberate rather than broken. Two letters at most:
// "Nepal Investment Mega Bank" is NI, not NIMB, because four letters in a
// small square stop being a mark and start being text.
func (p Page) Monogram(name string) string {
	var out []rune
	take := true
	for _, r := range name {
		switch {
		case r == ' ' || r == '-':
			take = true
		case take:
			out = append(out, r)
			take = false
			if len(out) == 2 {
				return string(out)
			}
		}
	}
	return string(out)
}
