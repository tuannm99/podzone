package orders

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// What became of the SMS that tells a buyer about the shipment.
const (
	SMSWaiting  = "waiting"
	SMSSent     = "sent"
	SMSNoNumber = "no_number"
	SMSFailed   = "failed"
)

// SMSStates are all of them.
var SMSStates = []string{SMSWaiting, SMSSent, SMSNoNumber, SMSFailed}

// dialing is how people write numbers at home.
type dialing struct {
	code string
	// home is what stands before a number at home, and falls away abroad.
	home string
	// mobile is the whole number, where only some can get an SMS or it has a fixed size.
	mobile *regexp.Regexp
}

var northAmerica = dialing{code: "1", mobile: regexp.MustCompile(`^\+1[2-9]\d{9}$`)}

var dialingOf = map[string]dialing{
	"VN": {code: "84", home: "0", mobile: regexp.MustCompile(`^\+84[35789]\d{8}$`)},
	"US": northAmerica,
	"CA": northAmerica,
	"GB": {code: "44", home: "0", mobile: regexp.MustCompile(`^\+447\d{9}$`)},
	"AU": {code: "61", home: "0", mobile: regexp.MustCompile(`^\+614\d{8}$`)},
}

var (
	anyNumber  = regexp.MustCompile(`^\+[1-9]\d{6,14}$`)
	separators = strings.NewReplacer(" ", "", ".", "", "-", "", "(", "", ")", "", "/", "", "\u00a0", "")
)

// SMSNumber reads a phone number as buyers write it, such as 0901 234 567 in Vietnam: +84901234567. It is empty when no
// SMS can go there.
func SMSNumber(phone, country string) string {
	phone = strings.TrimSpace(phone)
	if strings.HasPrefix(phone, "+") {
		// +44 (0)7700 900123
		phone = strings.Replace(phone, "(0)", "", 1)
	}
	number := separators.Replace(phone)
	if rest, ok := strings.CutPrefix(number, "00"); ok {
		number = "+" + rest
	}
	at, known := dialingOf[country]
	if !strings.HasPrefix(number, "+") {
		if !known {
			return ""
		}
		full := "+" + at.code + strings.TrimPrefix(number, at.home)
		if !at.mobile.MatchString(full) {
			// The code of the country, and only the + is missing.
			full = "+" + number
		}
		if !at.mobile.MatchString(full) {
			return ""
		}
		return full
	}
	if !anyNumber.MatchString(number) {
		return ""
	}
	for _, one := range dialingOf {
		if strings.HasPrefix(number, "+"+one.code) && !one.mobile.MatchString(number) {
			return ""
		}
	}
	return number
}

// TellsBuyer is whether the shipment is on its way with a number that the buyer can follow.
func (f *Fulfillment) TellsBuyer() bool {
	return f.Status == StatusShipped && f.ShipmentStatus != ShipmentDelivered &&
		f.ShipmentStatus != ShipmentDeliveryIssue && plain(f.TrackingNumber, 40) != ""
}

// ShippedSMS is what the buyer reads. It fits in one SMS and has no link, whatever people wrote into the names.
func (f *Fulfillment) ShippedSMS(shop, country string) string {
	carrier := plain(f.Carrier, 20)
	shop, tracking := plain(shop, 30), plain(f.TrackingNumber, 40)
	begin, by, number := "Your order is on its way", " with ", ", tracking number "
	if country == "VN" {
		begin, by, number = "Don hang cua ban da duoc gui", " qua ", ", ma van don "
	}
	if shop != "" {
		begin = shop + ": " + strings.ToLower(begin[:1]) + begin[1:]
	}
	if carrier != "" {
		begin += by + carrier
	}
	return begin + number + tracking + "."
}

// plain keeps letters and digits without accents, single spaces and dashes.
func plain(text string, most int) string {
	var out strings.Builder
	for _, r := range norm.NFD.String(strings.NewReplacer("đ", "d", "Đ", "D").Replace(text)) {
		switch {
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-'):
			out.WriteRune(r)
		case !unicode.Is(unicode.Mn, r):
			out.WriteByte(' ')
		}
	}
	short := strings.Join(strings.Fields(out.String()), " ")
	if len(short) > most {
		short = strings.TrimSpace(short[:most])
	}
	return short
}
