package orders

import (
	"fmt"
	"strings"
	"time"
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

// ShippedMail is what a buyer reads when one of the parcels of an order is on its way. link is the page of the order,
// or empty when that is closed.
func (f *Fulfillment) ShippedMail(shop, country string, parcels int, link string) (subject, text string) {
	shop, carrier, tracking := name(shop, 60), name(f.Carrier, 40), plain(f.TrackingNumber, 40)
	begin, of, by, number := "Your order", " from ", "Carrier: ", "Tracking number: "
	done, page := " is on its way", "See the order and where it is:"
	more := fmt.Sprintf("Your order comes in %d parcels. This is one of them, and each gets its own mail.", parcels)
	if country == "VN" {
		begin, of, by, number = "Đơn hàng của bạn", " ở ", "Đơn vị vận chuyển: ", "Mã vận đơn: "
		done, page = " đã được gửi đi", "Xem đơn hàng và nơi hàng đang ở:"
		more = fmt.Sprintf("Đơn của bạn có %d kiện. Đây là một kiện, mỗi kiện có một thư riêng.", parcels)
	}
	subject = begin
	if shop != "" {
		subject += of + shop
	}
	subject += done
	text = subject + ".\n\n"
	if carrier != "" {
		text += by + carrier + "\n"
	}
	text += number + tracking + "\n"
	if parcels > 1 {
		text += "\n" + more + "\n"
	}
	if link != "" {
		text += "\n" + page + "\n" + link + "\n"
	}
	return subject, text
}

// CancelledMail is what a buyer reads after an order was cancelled, or a part of it. refund is what is still to be
// paid. link is the page of the order, or empty when that is closed.
func CancelledMail(shop, country string, all bool, refund money.Money, link string) (subject, text string) {
	begin, of, done, page := "Your order", " from ", " was cancelled", "See the order:"
	rest, back := "The rest of the order goes on as before.", "To be paid back: "
	if !all {
		begin = "A part of your order"
	}
	if country == "VN" {
		begin, of, done, page = "Đơn hàng của bạn", " ở ", " đã bị huỷ", "Xem đơn hàng:"
		rest, back = "Phần còn lại của đơn vẫn được làm và giao như cũ.", "Số tiền sẽ hoàn lại: "
		if !all {
			begin = "Một phần đơn hàng của bạn"
		}
	}
	subject = begin
	if shop = name(shop, 60); shop != "" {
		subject += of + shop
	}
	subject += done
	text = subject + ".\n"
	if !all {
		text += rest + "\n"
	}
	if sign, ok := refund.Compare(money.Zero(refund.Currency())); ok && sign > 0 {
		text += "\n" + back + refund.Format() + "\n"
	}
	if link != "" {
		text += "\n" + page + "\n" + link + "\n"
	}
	return subject, text
}

// PaidBackMail is what a buyer reads after a person paid money back. day is as 2026-12-29. link is the page of the
// order, or empty when that is closed.
func PaidBackMail(shop, country string, sum money.Money, day, link string) (subject, text string) {
	begin, of, layout := "Money was paid back to you", " by ", "2 January 2006"
	paid, on, soon, page := "Paid back: ", "On: ", "Your bank may need some days until you see it.", "See the order:"
	if country == "VN" {
		begin, of, layout = "Bạn đã được hoàn tiền", " từ ", "02/01/2006"
		paid, on, soon, page = "Số tiền: ", "Ngày trả: ", "Ngân hàng có thể cần vài ngày để tiền về.", "Xem đơn hàng:"
	}
	subject = begin
	if shop = name(shop, 60); shop != "" {
		subject += of + shop
	}
	if at, err := time.Parse(time.DateOnly, day); err == nil {
		day = at.Format(layout)
	}
	text = subject + ".\n\n" + paid + sum.Format() + "\n" + on + day + "\n\n" + soon + "\n"
	if link != "" {
		text += "\n" + page + "\n" + link + "\n"
	}
	return subject, text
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
