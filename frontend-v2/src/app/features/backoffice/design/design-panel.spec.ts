import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { vi } from 'vitest';

import { fakeJwt } from '../../../../testing/jwt';
import { authInterceptor } from '../../../core/http/auth.interceptor';
import { TokenStorageService } from '../../../core/storage/token-storage.service';
import { OrderPage } from '../order-page/order-page.component';
import { ProductPage } from '../product-page/product-page.component';
import { PRODUCT, READY, driver, render, revision } from './design.testing';

describe('design tab', () => {
  let backend: HttpTestingController;
  let harness: RouterTestingHarness;
  let page: ReturnType<typeof driver>;

  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({
      providers: [
        provideRouter([
          { path: 't/:tenantId/backoffice/products/:productId', component: ProductPage },
          { path: 't/:tenantId/backoffice/orders/:orderId', component: OrderPage },
        ]),
        provideHttpClient(withInterceptors([authInterceptor])),
        provideHttpClientTesting(),
      ],
    });
    backend = TestBed.inject(HttpTestingController);
    page = driver(backend, () => harness);
    TestBed.inject(TokenStorageService).setToken(fakeJwt({ user_id: 7, active_tenant_id: 't1' }));
  });

  afterEach(() => {
    backend.verify();
    localStorage.clear();
  });

  const open = async ({
    product = PRODUCT,
    saved = undefined as ReturnType<typeof revision> | undefined,
    mayEdit = true,
  } = {}) => {
    harness = await RouterTestingHarness.create(
      '/t/t1/backoffice/products/p1?storeId=s1&tab=design',
    );
    (await page.next('POST', '/permissions:check')).flush({ allowed: mayEdit });
    (await page.next('GET', '/partners')).flush({});
    await page.answer('POST', '/graphql', { data: { product } });
    const revisions = await page.next('GET', '/mockup/v1/revisions');
    expect(revisions.request.params.get('product_id')).toBe('p1');
    revisions.flush({ revisions: saved ? [saved] : [] });
    await page.settle();
  };

  it('follows the images of the last revision and approves it', async () => {
    const running = render('print', '', 'running');
    await open({ saved: revision('r1', render('mockup', 'Black', 'queued'), running) });
    expect(page.text()).toContain('Making images: 0 of 2 ready…');
    expect(page.text()).toContain('Wait until all images are ready.');

    const failed = render('mockup', 'Black', 'failed', 'storage is away');
    await page.answer('GET', '/revisions/r1', revision('r1', failed, running));
    expect(page.text()).toContain('Making images: 1 of 2 ready…');
    expect(page.text()).toContain('storage is away');
    await page.answer('GET', '/revisions/r1', READY);
    expect(page.root().querySelector('img[alt="Mockup front in Black"]')).toBeTruthy();

    page.button('Approve').click();
    const approval = await page.answer('POST', '/graphql', {
      data: { product: { ...PRODUCT, approvedDesignRevisionId: 'r1' } },
    });
    expect(approval.body.query).toContain('approveProductDesign');
    expect(approval.body.variables).toEqual({ id: 'p1', revisionId: 'r1' });
    expect(page.text()).toContain('Approved');
    expect(page.button('Approve')).toBeUndefined();
    // It waits for two rounds of asking for the state, 2 seconds each.
  }, 15_000);

  it('does not approve failed images', async () => {
    await open({ saved: revision('r1', render('mockup', 'Black', 'failed')) });
    expect(page.button('Approve').disabled).toBe(true);
    expect(page.text()).toContain('Some images failed.');
  });

  it('shows what the server says against an approval', async () => {
    await open({ saved: READY });
    page.button('Approve').click();
    await page.answer('POST', '/graphql', {
      errors: [{ message: 'no photo in Pink', extensions: { code: 'FAILED_PRECONDITION' } }],
    });
    expect(page.root().querySelector('[role=alert]')?.textContent).toContain('no photo in Pink');
  });

  it('only shows the design to somebody who may not edit', async () => {
    await open({ saved: READY, mayEdit: false });
    expect(page.button('Open the editor')).toBeUndefined();
    expect(page.button('View the design')).toBeTruthy();
    expect(page.button('Approve')).toBeUndefined();
    expect(page.button('Print file: front')).toBeTruthy();
  });

  it('downloads the print files of an order with a new link', async () => {
    const money = { amount: '1.00', currency: 'USD' };
    const line = (id: string, designRevisionId: string | null) => ({
      id,
      productId: 'p1',
      fulfillmentOrderId: 'f1',
      designRevisionId,
      quantity: 1,
      title: id,
      sku: '',
      color: '',
      size: '',
      unitPrice: money,
      discount: money,
      total: money,
    });
    harness = await RouterTestingHarness.create('/t/t1/backoffice/orders/o1?storeId=s1');
    const order = {
      id: 'o1',
      status: 'queued',
      customerName: 'Alex',
      country: 'DE',
      createdAt: '2026-12-01T00:00:00Z',
      contactVisible: false,
      email: null,
      phone: null,
      shippingAddress: null,
      subtotal: money,
      shippingCharged: money,
      discount: money,
      tax: money,
      total: money,
      margin: null,
      lines: [line('Tee', 'r1'), line('Same tee', 'r1'), line('Mug', null)],
      fulfillmentOrders: [],
    };
    (await page.next('POST', '/permissions:check')).flush({ allowed: false });
    await page.answer('POST', '/graphql', { data: { order } });
    const files = (url: string) => ({ files: [{ side: 'front', url }] });
    // One request for both lines.
    await page.answer('GET', '/revisions/r1/print-files', files('http://files/old'));
    expect(page.text()).toContain('No print file');

    const opened: string[] = [];
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
      this: HTMLAnchorElement,
    ) {
      opened.push(this.href);
    });
    page.button('Download the print file of Tee, front').click();
    await page.answer('GET', '/revisions/r1/print-files', files('http://files/new'));
    expect(opened).toEqual(['http://files/new']);
    vi.restoreAllMocks();
  });
});
