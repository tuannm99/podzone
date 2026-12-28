package orders

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tuannm99/podzone/internal/podzone/domain/money"
)

// What became of the mail with the link to the order.
const (
	MailWaiting   = "waiting"
	MailSent      = "sent"
	MailNoAddress = "no_address"
	MailFailed    = "failed"
)

// MailStates are all of them.
var MailStates = []string{MailWaiting, MailSent, MailNoAddress, MailFailed}

// OrderedMail is what a buyer reads after ordering in a shop. link is the only address in it, whatever people wrote
// into the name of the shop.
func OrderedMail(shop, country string, total money.Money, link string) (subject, text string) {
	shop = name(shop, 60)
	if country == "VN" {
		at := ""
		if shop != "" {
			at = " ở " + shop
		}
		return "Đơn hàng của bạn" + at, "Cảm ơn bạn đã đặt hàng" + at + `.

Tổng cộng: ` + total.Format() + `

Xem đơn hàng và nơi hàng đang ở:
` + link + `

Ai có liên kết này đều xem được đơn hàng, nên bạn đừng gửi cho người lạ.
Nếu bạn không đặt hàng, hãy bỏ qua thư này.
`
	}
	at := ""
	if shop != "" {
		at = " from " + shop
	}
	return "Your order" + at, "Thank you for your order" + at + `.

Total: ` + total.Format() + `

See the order and where it is:
` + link + `

Everybody with this link sees the order, so do not pass it to strangers.
If you did not order anything, ignore this mail.
`
}

// name keeps letters of all languages, digits, single spaces and dashes, so no address of a page is left.
func name(text string, most int) string {
	kept := strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsDigit(r) || r == '-' {
			return r
		}
		return ' '
	}, text)), " ")
	if utf8.RuneCountInString(kept) > most {
		kept = strings.TrimSpace(string([]rune(kept)[:most]))
	}
	return kept
}
