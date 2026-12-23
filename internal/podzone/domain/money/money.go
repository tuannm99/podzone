// Package money counts exact amounts, in the smallest unit of a currency.
package money

import (
	"errors"
	"fmt"
	"maps"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// USD is the currency of the costs of a partner, which name none.
const USD = "USD"

// currencyDecimals lists the supported currencies with their ISO 4217 decimals.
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

const unknownText = "TBD"

// Money is an exact amount in the smallest unit of its currency. The zero value
// is an unknown amount, and a calculation with an unknown amount, or with two
// currencies, is unknown as well.
type Money struct {
	currency string
	minor    int64
}

func New(currency string, minor int64) (Money, error) {
	if !IsSupported(currency) {
		return Money{}, fmt.Errorf("unsupported currency %q", currency)
	}
	return Money{currency: currency, minor: minor}, nil
}

// Zero is a known amount of nothing. It is unknown for a currency that is
// not supported.
func Zero(currency string) Money {
	money, _ := New(currency, 0)
	return money
}

func IsSupported(currency string) bool {
	_, ok := currencyDecimals[currency]
	return ok
}

// Currencies lists the supported currencies.
func Currencies() []string {
	return slices.Sorted(maps.Keys(currencyDecimals))
}

var plainAmountPattern = regexp.MustCompile(`^\d+(\.\d+)?$`)

// ParseAmount reads an amount sent by a client, such as "12.50". It takes no
// sign, symbol or thousands separator.
func ParseAmount(raw string, currency string) (Money, error) {
	raw = strings.TrimSpace(raw)
	if !plainAmountPattern.MatchString(raw) {
		return Money{}, errors.New("must be a number such as 12.50")
	}
	return parseDigits(raw, currency)
}

// Parse is ParseAmount for a stored amount, which can be negative. Empty text is an unknown amount.
func Parse(raw string, currency string) (Money, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Money{}, nil
	}
	digits, negative := strings.CutPrefix(raw, "-")
	money, err := ParseAmount(digits, currency)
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
		return unknownText
	case USD:
		return "$" + m.Amount()
	default:
		return m.Amount() + " " + m.currency
	}
}

func (m Money) Currency() string {
	return m.currency
}
