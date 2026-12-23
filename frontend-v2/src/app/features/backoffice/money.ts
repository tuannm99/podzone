// The same currencies and decimals as internal/backoffice/domain/shared/money.go.
const DECIMALS: Record<string, number> = {
  USD: 2,
  EUR: 2,
  GBP: 2,
  CAD: 2,
  AUD: 2,
  NZD: 2,
  SGD: 2,
  JPY: 0,
  VND: 0,
};

export const CURRENCIES = Object.keys(DECIMALS);
export const DEFAULT_CURRENCY = 'USD';

export type Money = { amount: string; currency: string };

// For display only. Sums use the smallest unit, see below.
export function formatMoney(money: Money | null | undefined): string {
  if (!money) return 'Unknown';
  return new Intl.NumberFormat('en-US', {
    style: 'currency',
    currency: money.currency,
    currencyDisplay: 'narrowSymbol',
  }).format(Number(money.amount));
}

// The amount in the smallest unit, or null if the text is not an amount that the
// server accepts. Empty text is not an amount.
export function toMinorUnits(text: string, currency: string): bigint | null {
  const match = /^(\d+)(?:\.(\d+))?$/.exec(text.trim());
  const decimals = DECIMALS[currency];
  if (!match || decimals === undefined) return null;
  const fraction = (match[2] ?? '').replace(/0+$/, '');
  if (fraction.length > decimals) return null;
  return BigInt(match[1] + fraction.padEnd(decimals, '0'));
}

export function fromMinorUnits(minor: bigint, currency: string): Money {
  const decimals = DECIMALS[currency] ?? 0;
  const digits = (minor < 0n ? -minor : minor).toString().padStart(decimals + 1, '0');
  const split = digits.length - decimals;
  const amount = decimals ? `${digits.slice(0, split)}.${digits.slice(split)}` : digits;
  return { amount: (minor < 0n ? '-' : '') + amount, currency };
}
