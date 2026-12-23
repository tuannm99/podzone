import { formatMoney, fromMinorUnits, toMinorUnits } from './money';

describe('money', () => {
  it('reads only what the server accepts', () => {
    expect(toMinorUnits(' 12.5 ', 'USD')).toBe(1250n);
    expect(toMinorUnits('12.500', 'USD')).toBe(1250n);
    expect(toMinorUnits('250000', 'VND')).toBe(250000n);
    for (const text of ['', '-1', '1,5', '$5', '1.', '.5', '1.234', '1e3']) {
      expect(toMinorUnits(text, 'USD')).toBeNull();
    }
    expect(toMinorUnits('1.5', 'VND')).toBeNull();
  });

  it('writes amounts with the decimals of the currency', () => {
    expect(fromMinorUnits(5n, 'USD')).toEqual({ amount: '0.05', currency: 'USD' });
    expect(fromMinorUnits(-1250n, 'USD').amount).toBe('-12.50');
    expect(fromMinorUnits(250000n, 'VND').amount).toBe('250000');
    expect(formatMoney({ amount: '1234.50', currency: 'USD' })).toBe('$1,234.50');
    expect(formatMoney({ amount: '250000', currency: 'VND' })).toBe('₫250,000');
    expect(formatMoney(null)).toBe('Unknown');
  });
});
