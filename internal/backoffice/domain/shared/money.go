package shared

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// CurrencyUSD is the currency of amounts stored before orders had one, and of
// partner costs, which have none today.
const CurrencyUSD = "USD"

// currencyDecimals lists the supported currencies with their ISO 4217 decimals.
// frontend-v2/src/app/features/backoffice/money.ts has the same list.
var currencyDecimals = map[string]int{
	"USD": 2,
	"EUR": 2,
	"GBP": 2,
	"CAD": 2,
	"AUD": 2,
	"NZD": 2,
	"SGD": 2,
	"JPY": 0,
	"VND": 0,
}

// maxMinorUnits keeps every sum over one order inside an int64.
const maxMinorUnits = 1_000_000_000_000

const unknownMoneyText = "TBD"

// Money is an exact amount in the smallest unit of its currency. The zero value
// is an unknown amount, and a calculation with an unknown amount, or with two
// currencies, is unknown as well.
type Money struct {
	currency string
	minor    int64
}

func NewMoney(currency string, minor int64) (Money, error) {
	if !IsSupportedCurrency(currency) {
		return Money{}, fmt.Errorf("unsupported currency %q", currency)
	}
	return Money{currency: currency, minor: minor}, nil
}

// ZeroMoney is a known amount of nothing. It is unknown for a currency that is
// not supported.
func ZeroMoney(currency string) Money {
	money, _ := NewMoney(currency, 0)
	return money
}

func IsSupportedCurrency(currency string) bool {
	_, ok := currencyDecimals[currency]
	return ok
}

// ZeroDecimalCurrencies lists the currencies whose smallest unit is the currency
// itself.
func ZeroDecimalCurrencies() []string {
	out := make([]string, 0, len(currencyDecimals))
	for currency, decimals := range currencyDecimals {
		if decimals == 0 {
			out = append(out, currency)
		}
	}
	slices.Sort(out)
	return out
}

var (
	plainAmountPattern   = regexp.MustCompile(`^\d+(\.\d+)?$`)
	writtenAmountPattern = regexp.MustCompile(`^(\d+|\d{1,3}(,\d{3})+)(\.\d+)?$`)
)

// ParseAmount reads an amount sent by a client, such as "12.50". It takes no
// sign, symbol or thousands separator.
func ParseAmount(raw string, currency string) (Money, error) {
	raw = strings.TrimSpace(raw)
	if !plainAmountPattern.MatchString(raw) {
		return Money{}, errors.New("must be a number such as 12.50")
	}
	return parseDigits(raw, currency)
}

// ParseMoney reads an amount written for people, such as "$12.50", "$-1.00",
// "1,200.00" or "12.50 USD". Partner costs and settlement updates use it.
func ParseMoney(raw string, currency string) (Money, error) {
	text := strings.ToUpper(strings.TrimSpace(raw))
	text = strings.TrimSpace(strings.TrimPrefix(text, currency))
	text = strings.TrimSpace(strings.TrimSuffix(text, currency))
	text, negative := strings.CutPrefix(text, "-")
	if currency == CurrencyUSD {
		text = strings.TrimSpace(strings.TrimPrefix(text, "$"))
	}
	if !negative {
		text, negative = strings.CutPrefix(text, "-")
	}
	if !writtenAmountPattern.MatchString(text) {
		return Money{}, errors.New("invalid money")
	}
	money, err := parseDigits(strings.ReplaceAll(text, ",", ""), currency)
	if err != nil {
		return Money{}, err
	}
	if negative {
		money.minor = -money.minor
	}
	return money, nil
}

func parseDigits(raw string, currency string) (Money, error) {
	decimals, ok := currencyDecimals[currency]
	if !ok {
		return Money{}, fmt.Errorf("unsupported currency %q", currency)
	}
	whole, fraction, _ := strings.Cut(raw, ".")
	fraction = strings.TrimRight(fraction, "0")
	if len(fraction) > decimals {
		return Money{}, fmt.Errorf("takes at most %d decimals in %s", decimals, currency)
	}
	minor, err := strconv.ParseInt(whole+fraction+strings.Repeat("0", decimals-len(fraction)), 10, 64)
	if err != nil || minor > maxMinorUnits {
		return Money{}, errors.New("is too large")
	}
	return Money{currency: currency, minor: minor}, nil
}

func (m Money) IsKnown() bool {
	return m.currency != ""
}

func (m Money) IsNegative() bool {
	return m.minor < 0
}

func (m Money) Add(other Money) Money {
	if !m.IsKnown() || m.currency != other.currency {
		return Money{}
	}
	return Money{currency: m.currency, minor: m.minor + other.minor}
}

func (m Money) Sub(other Money) Money {
	if !m.IsKnown() || m.currency != other.currency {
		return Money{}
	}
	return Money{currency: m.currency, minor: m.minor - other.minor}
}

func (m Money) MulInt(qty int) Money {
	return Money{currency: m.currency, minor: m.minor * int64(qty)}
}

// Share returns part/whole of the amount, rounded down.
func (m Money) Share(part Money, whole Money) Money {
	if !m.IsKnown() || m.currency != part.currency || m.currency != whole.currency {
		return Money{}
	}
	if whole.minor == 0 {
		return Money{currency: m.currency}
	}
	product := new(big.Int).Mul(big.NewInt(m.minor), big.NewInt(part.minor))
	return Money{currency: m.currency, minor: product.Div(product, big.NewInt(whole.minor)).Int64()}
}

// In returns the amount if it is in that currency, and unknown otherwise. An order
// stores all its amounts in one currency and nothing is converted.
func (m Money) In(currency string) Money {
	if m.currency != currency {
		return Money{}
	}
	return m
}

// Compare orders two known amounts of one currency. ok is false for any others.
func (m Money) Compare(other Money) (result int, ok bool) {
	if !m.IsKnown() || m.currency != other.currency {
		return 0, false
	}
	switch {
	case m.minor < other.minor:
		return -1, true
	case m.minor > other.minor:
		return 1, true
	default:
		return 0, true
	}
}

// Amount is the plain number, such as "12.50" or "-1.00".
func (m Money) Amount() string {
	decimals := currencyDecimals[m.currency]
	sign, minor := "", m.minor
	if minor < 0 {
		sign, minor = "-", -minor
	}
	digits := strconv.FormatInt(minor, 10)
	if decimals == 0 {
		return sign + digits
	}
	if missing := decimals + 1 - len(digits); missing > 0 {
		digits = strings.Repeat("0", missing) + digits
	}
	split := len(digits) - decimals
	return sign + digits[:split] + "." + digits[split:]
}

// Format is the amount as text for people.
func (m Money) Format() string {
	switch m.currency {
	case "":
		return unknownMoneyText
	case CurrencyUSD:
		return "$" + m.Amount()
	default:
		return m.Amount() + " " + m.currency
	}
}

func (m Money) Currency() string {
	return m.currency
}

// MinorUnits is the stored value, or nil for an unknown amount.
func (m Money) MinorUnits() *int64 {
	if !m.IsKnown() {
		return nil
	}
	minor := m.minor
	return &minor
}

// MoneyFromMinorUnits is the reverse of MinorUnits.
func MoneyFromMinorUnits(currency string, minor *int64) Money {
	if minor == nil {
		return Money{}
	}
	money, _ := NewMoney(currency, *minor)
	return money
}
