package web

import (
	"encoding/json"
	"html/template"
	"math"
	"strconv"
	"strings"
)

// Fact is one row of the property details table.
type Fact struct {
	Label string
	Value string
}

// Facts builds that table, leaving out anything the row does not carry.
//
// A column with no value is omitted rather than rendered as a dash: a table of
// dashes reads as missing data about the property, when it usually means the
// field does not apply to that kind of property at all.
func (p Page) Facts() []Fact {
	l, ok := p.Data.(*Listing)
	if !ok {
		return nil
	}
	// Which schedule this is, decided by the kind rather than by whether the
	// particulars happen to be filled in. A notice recorded as a vehicle with
	// no vehicle row yet should show a short schedule, not a property's one
	// offering it a bedroom count.
	if l.Property.IsVehicle() {
		return p.vehicleFacts(l.Property)
	}
	return p.propertyFacts(l.Property)
}

// vehicleFacts is the schedule a vehicle notice carries.
//
// Ordered the way the paperwork is read rather than the way the columns are
// stored: what it is, then what it has done, then the numbers that have to
// match the vehicle in the yard, then the two clearances that are a cost to
// whoever wins it, and last where to go and look at it.
//
// The identity plate at the top of the page shows the registration, name and
// year again. That repetition is deliberate and already the house style — the
// masthead sets the minimum bid twice, compact and in full — because the block
// is a headline and this is the record.
func (p Page) vehicleFacts(prop Property) []Fact {
	facts := []Fact{
		// Its own label: "Property type — Truck" was what the shared one
		// produced, which is a schedule arguing with itself in its first row.
		{p.S("detail.facts.vehicleType"), p.TypeLabel(prop.Type)},
		{p.S("detail.facts.offeredBy"), prop.Organization.Display(p.Lang)},
	}
	v := prop.Vehicle
	if v == nil {
		// Nothing recorded yet. Where it is, is still true.
		return append(facts, Fact{p.S("detail.facts.location"), prop.Where()})
	}

	add := func(label, value string) {
		if value != "" {
			facts = append(facts, Fact{label, value})
		}
	}
	add(p.S("detail.facts.make"), v.Make)
	add(p.S("detail.facts.model"), v.Model)
	if v.ManufactureYear != nil && *v.ManufactureYear > 0 {
		add(p.S("detail.facts.manufactureYear"), strconv.Itoa(*v.ManufactureYear))
	}
	if v.OdometerKm != nil && *v.OdometerKm > 0 {
		add(p.S("detail.facts.odometer"), p.Km(*v.OdometerKm))
	}
	if v.EngineCC != nil && *v.EngineCC > 0 {
		add(p.S("detail.facts.engine"), p.CC(*v.EngineCC))
	}
	add(p.S("detail.facts.fuel"), p.FuelLabel(v.Fuel))
	add(p.S("detail.facts.transmission"), p.TransmissionLabel(v.Transmission))
	if v.Seats != nil && *v.Seats > 0 {
		add(p.S("detail.facts.seats"), strconv.Itoa(*v.Seats))
	}
	add(p.S("detail.facts.colour"), v.Colour)
	add(p.S("detail.facts.condition"), p.ConditionLabel(v.Condition))

	add(p.S("detail.facts.registration"), v.RegistrationNo)
	add(p.S("detail.facts.chassis"), v.ChassisNo)
	add(p.S("detail.facts.engineNo"), v.EngineNo)

	if v.InsuranceUntil != nil {
		add(p.S("detail.facts.insuranceUntil"), p.DateOnly(*v.InsuranceUntil))
	}
	if v.TaxClearedUntil != nil {
		add(p.S("detail.facts.taxClearedUntil"), p.DateOnly(*v.TaxClearedUntil))
	}

	add(p.S("detail.facts.location"), prop.Where())
	add(p.S("detail.facts.inspectionAt"), v.InspectionAt)
	return facts
}

// propertyFacts is the schedule real estate carries, which is the one this
// page has always shown.
func (p Page) propertyFacts(prop Property) []Fact {
	facts := []Fact{
		{p.S("detail.facts.type"), p.TypeLabel(prop.Type)},
		{p.S("detail.facts.offeredBy"), prop.Organization.Display(p.Lang)},
		{p.S("detail.facts.location"), prop.Where()},
	}
	if prop.Address != "" {
		facts = append(facts, Fact{p.S("detail.facts.address"), prop.Address})
	}
	if area := p.area(prop); area != "" {
		facts = append(facts, Fact{p.S("detail.facts.landArea"), area})
	}
	if prop.RoadAccess != "" {
		facts = append(facts, Fact{p.S("detail.facts.roadAccess"), prop.RoadAccess})
	}
	if prop.BuiltYear != nil && *prop.BuiltYear > 0 {
		facts = append(facts, Fact{p.S("detail.facts.builtYear"), strconv.Itoa(*prop.BuiltYear)})
	}
	// What the building actually is.
	//
	// The editor has always collected these, the database has always stored
	// them and their labels have sat in both dictionaries unused: a notice
	// recorded as four storeys and south-facing told a bidder neither. Each
	// is omitted when absent rather than shown as a dash, because a plot of
	// land has no bedrooms — that is not missing data.
	if prop.Floors != nil && *prop.Floors > 0 {
		facts = append(facts, Fact{p.S("detail.facts.floors"), strconv.Itoa(*prop.Floors)})
	}
	if prop.Bedrooms != nil && *prop.Bedrooms > 0 {
		facts = append(facts, Fact{p.S("detail.facts.bedrooms"), strconv.Itoa(*prop.Bedrooms)})
	}
	if prop.Bathrooms != nil && *prop.Bathrooms > 0 {
		facts = append(facts, Fact{p.S("detail.facts.bathrooms"), strconv.Itoa(*prop.Bathrooms)})
	}
	if prop.Facing != "" {
		facts = append(facts, Fact{p.S("detail.facts.facing"), prop.Facing})
	}
	return facts
}

// area reads as the notices write it: aana first, since that is the unit the
// paperwork uses, with the metric figure beside it when both are recorded.
// Hill-region land measure: 1 ropani = 16 aana, 1 aana = 4 paisa,
// 1 paisa = 4 daam.
const (
	aanaPerRopani = 16
	paisaPerAana  = 4
	daamPerPaisa  = 4
)

// ropaniAana renders a decimal number of aana the way the paperwork writes it.
//
// Areas are stored as aana because that is the one unit every property has,
// but a Nepali notice prints ropani-aana-paisa-daam and a reader comparing
// this page against the newspaper needs the same figure in the same form.
// Rounded to whole daam first, so the parts always sum back to the stored
// value instead of drifting by a fraction nobody can see.
func ropaniAana(aana float64) string {
	totalDaam := int(math.Round(aana * paisaPerAana * daamPerPaisa))
	perRopani := aanaPerRopani * paisaPerAana * daamPerPaisa

	ropani := totalDaam / perRopani
	rest := totalDaam % perRopani
	a := rest / (paisaPerAana * daamPerPaisa)
	rest %= paisaPerAana * daamPerPaisa
	paisa := rest / daamPerPaisa
	daam := rest % daamPerPaisa

	return strconv.Itoa(ropani) + "-" + strconv.Itoa(a) + "-" +
		strconv.Itoa(paisa) + "-" + strconv.Itoa(daam)
}

func (p Page) area(prop Property) string {
	var parts []string
	if prop.LandAreaAana != nil && *prop.LandAreaAana > 0 {
		parts = append(parts, trimFloat(*prop.LandAreaAana, 2)+" "+p.S("common.aana")+
			" ("+ropaniAana(*prop.LandAreaAana)+")")
	}
	if prop.LandAreaSqm != nil && *prop.LandAreaSqm > 0 {
		parts = append(parts, trimFloat(*prop.LandAreaSqm, 2)+" m²")
	}
	return strings.Join(parts, " · ")
}

// JSONLD describes the listing to a search engine in the vocabulary it reads.
//
// Marshalled rather than written as a string: a title with a quote in it would
// otherwise produce a document that fails to parse, and the one thing worse
// than no structured data is structured data a crawler rejects.
func (p Page) JSONLD() template.JS {
	l, ok := p.Data.(*Listing)
	if !ok {
		return ""
	}
	prop := l.Property

	offer := map[string]any{
		"@type":         "Offer",
		"price":         strconv.FormatFloat(l.MinimumBid, 'f', -1, 64),
		"priceCurrency": "NPR",
		"availability":  "https://schema.org/InStock",
	}
	if !l.Open() {
		offer["availability"] = "https://schema.org/SoldOut"
	}
	if p.Canonical != "" {
		offer["url"] = p.Canonical
	}

	doc := map[string]any{
		"@context": "https://schema.org",
		"@type":    "Product",
		"name":     prop.Title,
		"offers":   offer,
		"seller": map[string]any{
			"@type": "Organization",
			"name":  prop.Organization.Display(p.Lang),
		},
	}
	if prop.Description != "" {
		doc["description"] = prop.Description
	}
	if images := imageURLs(prop); len(images) > 0 {
		doc["image"] = images
	}

	raw, err := json.Marshal(doc)
	if err != nil {
		return ""
	}
	return template.JS(raw)
}

func imageURLs(prop Property) []string {
	out := make([]string, 0, len(prop.Images))
	for _, img := range prop.Images {
		out = append(out, img.URL)
	}
	return out
}
