package routing

import (
	"slices"
	"strings"
)

const (
	regionEuropeanUnion = "eu"
	regionUnitedKingdom = "uk"
	regionWorldwide     = "worldwide"
)

const euMembers = " AT BE BG CY CZ DE DK EE ES FI FR GR HR HU IE IT LT LU LV MT NL PL PT RO SE SI SK "

// Destination is where an order goes: the regions of partners that cover it, the
// most specific first.
type Destination struct {
	label   string
	regions []string
}

func DestinationForCountry(country string) Destination {
	country = strings.ToUpper(strings.TrimSpace(country))
	if country == "" {
		return Destination{}
	}
	regions := []string{strings.ToLower(country)}
	if country == "GB" {
		regions = append(regions, regionUnitedKingdom)
	}
	if strings.Contains(euMembers, " "+country+" ") {
		regions = append(regions, regionEuropeanUnion)
	}
	return Destination{label: country, regions: append(regions, regionWorldwide)}
}

// destinationForRegion serves orders made before orders had an address. Those kept
// the region that was typed in.
func destinationForRegion(region string) Destination {
	region = normalizeLabel(region)
	if region == "" {
		return Destination{}
	}
	return Destination{label: region, regions: []string{region, regionWorldwide}}
}

// coveredBy tells whether a partner ships there. A partner without regions ships
// anywhere, and an unknown destination excludes nobody.
func (d Destination) coveredBy(regions []string) bool {
	if len(regions) == 0 || len(d.regions) == 0 {
		return true
	}
	for _, region := range regions {
		if slices.Contains(d.regions, normalizeLabel(region)) {
			return true
		}
	}
	return false
}

func normalizeLabel(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

// sameProductType ignores case, spaces, "-" and "_": partners write "tshirt",
// "T-Shirt" and "t_shirt".
func sameProductType(left string, right string) bool {
	return productTypeKey(left) == productTypeKey(right)
}

func productTypeKey(raw string) string {
	return strings.NewReplacer(" ", "", "-", "", "_", "").Replace(normalizeLabel(raw))
}
