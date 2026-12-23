import { combineVariants, toDraft, toProductInput } from './product.types';

describe('product form', () => {
  const from = { colors: 'Đỏ, White, white', sizes: 'S, M,L', baseCost: '8', retailPrice: '20' };

  it('makes every combination once', () => {
    const draft = { ...toDraft(), title: 'Vintage Tee' };
    const added = combineVariants(draft, from);
    expect(added.map((variant) => variant.sku)).toEqual([
      'VINTAGE-TEE-DO-S',
      'VINTAGE-TEE-DO-M',
      'VINTAGE-TEE-DO-L',
      'VINTAGE-TEE-WHITE-S',
      'VINTAGE-TEE-WHITE-M',
      'VINTAGE-TEE-WHITE-L',
    ]);
    const more = combineVariants({ ...draft, variants: added }, { ...from, sizes: 'm, XL' });
    expect(more.map((variant) => `${variant.color} ${variant.size}`)).toEqual([
      'Đỏ XL',
      'White XL',
    ]);
    expect(new Set([...added, ...more].map((variant) => variant.key)).size).toBe(8);
  });

  it('makes one variant without options', () => {
    const [mug, ...rest] = combineVariants(
      { ...toDraft(), title: 'Mug' },
      { colors: '', sizes: ' ', baseCost: '', retailPrice: '12' },
    );
    expect(rest).toEqual([]);
    expect(mug).toMatchObject({ sku: 'MUG', color: '', size: '' });
  });

  it('sends unknown amounts as null and no internal key', () => {
    const draft = { ...toDraft(), title: 'Mug' };
    draft.variants = combineVariants(draft, { ...from, colors: '', sizes: '', baseCost: ' ' });
    const input = toProductInput(draft);
    expect(input.preferredPartnerId).toBeNull();
    expect(input.variants[0]).toEqual({
      id: null,
      sku: 'MUG',
      color: '',
      size: '',
      baseCost: null,
      retailPrice: '20',
      archived: false,
    });
  });
});
