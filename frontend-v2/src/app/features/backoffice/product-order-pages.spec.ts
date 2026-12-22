import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
  type TestRequest,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { vi } from 'vitest';

import { fakeJwt } from '../../../testing/jwt';
import { TokenStorageService } from '../../core/storage/token-storage.service';
import { NewOrderPage } from './new-order-page/new-order-page.component';
import { OrderListPage } from './order-list-page/order-list-page.component';
import { OrderPage } from './order-page/order-page.component';
import { ProductListPage } from './product-list-page/product-list-page.component';
import { ProductPage } from './product-page/product-page.component';

const usd = (amount: string) => ({ amount, currency: 'USD' });

const PRODUCT = {
  id: 'p1',
  version: 3,
  title: 'Vintage Tee',
  description: '',
  productType: 't-shirt',
  preferredPartnerId: null,
  currency: 'USD',
  status: 'active',
  approvedDesignRevisionId: null,
  variants: [
    {
      id: 'v1',
      sku: 'TEE-B',
      color: 'Black',
      size: 'M',
      baseCost: null,
      retailPrice: usd('20.10'),
      archived: false,
    },
    {
      id: 'v2',
      sku: 'TEE-OLD',
      color: 'Red',
      size: 'M',
      baseCost: usd('8.00'),
      retailPrice: usd('20.00'),
      archived: true,
    },
  ],
  createdAt: '2026-12-01T00:00:00Z',
  updatedAt: '2026-12-01T00:00:00Z',
};

const FULFILLMENT = {
  id: 'f1',
  partner: 'Fulfill Fast',
  status: 'shipped',
  routingBlockReason: '',
  exceptionType: '',
  exceptionStatus: '',
  shipmentStatus: 'in_transit',
  shipmentCarrier: 'UPS',
  shipmentTrackingNumber: '1Z9',
  shipmentTrackingUrl: 'javascript:alert(1)',
  fulfillmentCost: '$7.00',
  shippingCost: '$2.00',
  realizedMargin: '$11.00',
  activityLog: [{ actor: 'system', message: 'Order created', createdAt: '2026-12-01T00:00:00Z' }],
};

const ORDER = {
  id: 'o1',
  status: 'needs_attention',
  customerName: 'Alex',
  country: 'DE',
  createdAt: '2026-12-01T00:00:00Z',
  contactVisible: true,
  email: 'alex@example.com',
  phone: '',
  shippingAddress: {
    line1: 'Hauptstr. 1',
    line2: '',
    city: 'Berlin',
    region: '',
    postalCode: '10115',
    country: 'DE',
  },
  subtotal: usd('40.20'),
  shippingCharged: usd('5.00'),
  discount: usd('0.00'),
  tax: usd('0.00'),
  total: usd('45.20'),
  margin: null,
  lines: ['f1', 'f2'].map((fulfillmentOrderId, index) => ({
    id: `l${index}`,
    productId: 'p1',
    fulfillmentOrderId,
    designRevisionId: null,
    quantity: 1,
    title: ['Vintage Tee', 'Mug'][index],
    sku: 'SKU',
    color: '',
    size: '',
    unitPrice: usd('20.10'),
    discount: usd('0.00'),
    total: usd('20.10'),
  })),
  fulfillmentOrders: [
    FULFILLMENT,
    {
      ...FULFILLMENT,
      id: 'f2',
      partner: '',
      status: 'routing_blocked',
      routingBlockReason: 'no partner supports the requested product type',
      realizedMargin: 'TBD',
    },
  ],
};

describe('product and order pages', () => {
  let backend: HttpTestingController;
  let harness: RouterTestingHarness;

  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({
      providers: [
        provideRouter([
          {
            path: 't/:tenantId/backoffice',
            children: [
              { path: 'products', component: ProductListPage },
              { path: 'products/new', component: ProductPage },
              { path: 'products/:productId', component: ProductPage },
              { path: 'orders', component: OrderListPage },
              { path: 'orders/new', component: NewOrderPage },
              { path: 'orders/:orderId', component: OrderPage },
            ],
          },
        ]),
        provideHttpClient(),
        provideHttpClientTesting(),
      ],
    });
    backend = TestBed.inject(HttpTestingController);
    TestBed.inject(TokenStorageService).setToken(fakeJwt({ user_id: 7, active_tenant_id: 't1' }));
  });

  afterEach(() => {
    backend.verify();
    localStorage.clear();
  });

  const root = () => harness.routeNativeElement!;
  const text = () => (root().textContent ?? '').replace(/\s+/g, ' ');
  const settle = async () => {
    // Lets the promises after an answer finish.
    await new Promise((resolve) => setTimeout(resolve));
    await harness.fixture.whenStable();
  };
  const next = (match: string): Promise<TestRequest> =>
    vi.waitFor(() =>
      backend.expectOne((r) =>
        r.url.endsWith('/graphql') ? String(r.body.query).includes(match) : r.url.endsWith(match),
      ),
    );
  const open = async (path: string) => {
    harness = await RouterTestingHarness.create(`/t/t1/backoffice/${path}?storeId=s1`);
  };
  const allow = async (allowed: boolean) => {
    const check = await next('/permissions:check');
    check.flush({ allowed });
    return check.request.body as { permission: string; resource: string };
  };
  // `leaves`: the answer opens another page, which waits for its own requests.
  const answer = async (match: string, data: unknown, leaves = false) => {
    const request = await next(match);
    expect(request.request.headers.get('X-Store-ID')).toBe('s1');
    request.flush({ data });
    if (!leaves) await settle();
    return request.request.body.variables;
  };
  const refuse = async (match: string, message: string, extensions: object) => {
    (await next(match)).flush({ errors: [{ message, extensions }] });
    await settle();
  };
  const noPartners = async () =>
    (await next('/partners')).flush({}, { status: 403, statusText: 'Forbidden' });
  const input = (label: string) => {
    const byAria = root().querySelector<HTMLInputElement>(`[aria-label="${label}"]`);
    if (byAria) return byAria;
    const owner = [...root().querySelectorAll('label')].find((item) =>
      item.textContent?.trim().startsWith(label),
    )!;
    return (owner.querySelector('input, select, textarea') ??
      root().querySelector(`#${owner.htmlFor}`)) as HTMLInputElement;
  };
  const fill = async (label: string, value: string, event = 'input') => {
    const element = input(label);
    element.value = value;
    element.dispatchEvent(new Event(event));
    await settle();
  };
  const button = (label: string) =>
    [...root().querySelectorAll('button')].find(
      (item) => (item.getAttribute('aria-label') ?? item.textContent?.trim()) === label,
    );
  const click = async (label: string) => {
    button(label)!.click();
    await settle();
  };

  it('lists products and offers a new one only to editors', async () => {
    await open('products');
    expect(await allow(false)).toMatchObject({
      permission: 'store_config:update',
      resource: 'podzone:tenant/t1/store/s1',
    });
    await answer('query Products', { products: { items: [PRODUCT], pageInfo: { total: 1 } } });
    const link = root().querySelector<HTMLAnchorElement>('td a')!;
    expect(link.getAttribute('href')).toBe('/t/t1/backoffice/products/p1?storeId=s1');
    expect(text()).toContain('Active');
    expect(text()).not.toContain('New product');
  });

  it('shows the error and the empty state of a list', async () => {
    await open('orders');
    await allow(true);
    await refuse('query Orders', 'database is down', {});
    expect(text()).toContain('database is down');
    expect(text()).toContain('New order');
    void TestBed.inject(Router).navigateByUrl('/t/t1/backoffice/orders?storeId=s1&search=zz');
    const variables = await answer('query Orders', { orders: { items: [], pageInfo: null } });
    expect(variables.collection.search).toBe('zz');
    expect(text()).toContain('No orders');
  });

  it('creates a product with every combination', async () => {
    await open('products/new');
    await allow(true);
    await noPartners();
    await settle();
    expect(text()).not.toContain('Preferred partner');
    await fill('Title', 'Tee');
    await fill('Product type', 't-shirt');
    await fill('Colors', 'Black, White');
    await fill('Sizes', 'S, M, L');
    await fill('Price for new variants', '20');
    await click('Add variants');
    expect(root().querySelectorAll('tbody tr').length).toBe(6);
    await fill('Price of variant 1', 'free');
    expect(text()).toContain('"free" is not an amount in USD.');
    expect(button('Save')!.disabled).toBe(true);
    await fill('Price of variant 1', '21.50');

    await click('Save');
    await refuse('mutation CreateProduct', 'sku is too long', {
      code: 'BAD_USER_INPUT',
      field: 'variants.2.sku',
    });
    expect(text()).toContain('sku is too long');
    expect(input('SKU of variant 3').getAttribute('aria-invalid')).toBe('true');

    await click('Save');
    const { input: sent } = await answer('mutation CreateProduct', { product: PRODUCT }, true);
    expect(sent.variants.length).toBe(6);
    expect(sent.variants[0]).toMatchObject({ sku: 'TEE-BLACK-S', retailPrice: '21.50' });
    await vi.waitFor(() =>
      expect(TestBed.inject(Router).url).toBe('/t/t1/backoffice/products/p1?storeId=s1'),
    );
    await allow(true);
    await noPartners();
    await answer('query Product(', { product: PRODUCT });
  });

  it('keeps edits after a conflict until they are discarded', async () => {
    await open('products/p1');
    await allow(true);
    (await next('/partners')).flush({ partners: [{ id: 'prt-1', name: 'Fulfill Fast' }] });
    await answer('query Product(', { product: PRODUCT });
    expect(text()).toContain('Fulfill Fast');
    expect(button('Save')!.disabled).toBe(true);

    await fill('Title', 'My title');
    expect(button('Archive')).toBeUndefined();
    await click('Save');
    const request = await next('mutation UpdateProduct');
    expect(request.request.body.variables).toMatchObject({ id: 'p1', version: 3 });
    request.flush({ errors: [{ message: 'changed by someone else', extensions: {} }] });
    await settle();
    expect(input('Title').value).toBe('My title');
    expect(text()).toContain('changed by someone else');

    button('Discard changes')!.click();
    await answer('query Product(', { product: { ...PRODUCT, version: 4, title: 'Theirs' } });
    expect(input('Title').value).toBe('Theirs');
    expect(text()).not.toContain('changed by someone else');

    await click('Archive');
    await answer('mutation SetProductStatus', {
      product: { ...PRODUCT, version: 5, status: 'archived' },
    });
    expect(button('Back to draft')).toBeDefined();
  });

  it('shows a product read-only without permission', async () => {
    await open('products/p1');
    await allow(false);
    await noPartners();
    await answer('query Product(', { product: PRODUCT });
    expect(input('Title').disabled).toBe(true);
    expect(input('SKU of variant 1').disabled).toBe(true);
    expect(root().querySelectorAll('form button').length).toBe(0);
  });

  it('creates an order and repeats a lost request with the same id', async () => {
    await open('orders/new');
    await allow(true);
    const search = await answer('query OrderableProducts', {
      products: {
        items: [
          PRODUCT,
          {
            ...PRODUCT,
            id: 'p2',
            currency: 'EUR',
            variants: [{ ...PRODUCT.variants[0], id: 'v3', sku: 'EURO' }],
          },
        ],
        pageInfo: { hasNext: false },
      },
    });
    expect(search.collection.filters).toEqual([
      { field: 'status', operator: 'EQ', values: ['active'] },
    ]);
    expect(button('Add TEE-OLD')).toBeUndefined();
    await click('Add TEE-B');
    expect(button('Add EURO')!.disabled).toBe(true);
    await fill('Quantity of TEE-B', '3');
    await fill('Shipping charged', '5');
    await fill('Discount', '0.30');
    expect(text()).toContain('Subtotal$60.30');
    expect(text()).toContain('$65.00');
    await fill('Discount', '60.31');
    expect(text()).toContain('Check the quantities and amounts.');
    await fill('Discount', '');
    await fill('Name', 'Alex');
    await fill('Address', 'Hauptstr. 1');
    await fill('City', 'Berlin');
    expect(button('Create order')!.disabled).toBe(true);
    await fill('Country', 'DE', 'change');

    await click('Create order');
    const lost = await next('mutation CreateOrder');
    const first = lost.request.body.variables.input;
    lost.error(new ProgressEvent('error'));
    await settle();
    await click('Create order');
    const { input: second } = await answer(
      'mutation CreateOrder',
      { createOrder: { id: 'o1' } },
      true,
    );
    expect(second).toEqual(first);
    expect(second.requestId).toMatch(/^[0-9a-f]{32}$/);
    expect(second).toMatchObject({
      customerName: 'Alex',
      shippingAddress: { country: 'DE' },
      lines: [{ variantId: 'v1', quantity: 3 }],
      shippingCharged: '5',
      discount: null,
    });
    await answer('query Order(', { order: ORDER });
    expect(TestBed.inject(Router).url).toBe('/t/t1/backoffice/orders/o1?storeId=s1');
  });

  it('shows an order with one card for each partner', async () => {
    await open('orders/o1');
    await answer('query Order(', { order: ORDER });
    expect(text()).toContain('Needs attention');
    expect(text()).toContain('Hauptstr. 1');
    expect(text()).toContain('Germany');
    expect(text()).toContain('The margin is unknown until every cost is known.');
    const [shipped, blocked] = root().querySelectorAll('section');
    expect(shipped.textContent).toContain('Fulfill Fast');
    expect(shipped.textContent).toContain('Vintage Tee');
    expect(shipped.textContent).not.toContain('Mug');
    expect(shipped.querySelector('a')).toBeNull();
    expect(blocked.textContent).toContain('No partner supports the requested product type');
    expect(blocked.textContent).toContain('Mug');
    expect(blocked.textContent).toContain('Unknown');
  });

  it('tells a hidden address from one that was never recorded', async () => {
    const contact = { email: null, phone: null, shippingAddress: null };
    await open('orders/o1');
    await answer('query Order(', { order: { ...ORDER, ...contact, contactVisible: false } });
    expect(text()).toContain('You need permission to edit this store');
    expect(text()).not.toContain('No address was recorded');

    void TestBed.inject(Router).navigateByUrl('/t/t1/backoffice/orders/o2?storeId=s1');
    await answer('query Order(', { order: { ...ORDER, ...contact, id: 'o2', country: '' } });
    expect(text()).toContain('No address was recorded');
  });
});
