import { provideHttpClient, withInterceptors } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
  type TestRequest,
} from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { vi } from 'vitest';

import { fakeJwt } from '../../../../testing/jwt';
import { authInterceptor } from '../../../core/http/auth.interceptor';
import { TokenStorageService } from '../../../core/storage/token-storage.service';
import { OrderPage } from '../order-page/order-page.component';
import { ProductPage } from '../product-page/product-page.component';

const side = (name: string, overlaps: string[] = [], mainView = name) => ({
  name,
  imageWidth: 2000,
  imageHeight: 2000,
  printCorners: [
    { x: 600, y: 500 },
    { x: 1400, y: 500 },
    { x: 1400, y: 1567 },
    { x: 600, y: 1567 },
  ],
  printWidthMm: 300,
  printHeightMm: 400,
  baseUrl: 'http://files/base',
  maskUrl: 'http://files/mask',
  productMaskUrl: 'http://files/product',
  shadingUrl: 'http://files/shading',
  displacementUrl: 'http://files/displacement',
  displacementPx: 10,
  mainView,
  overlaps,
});
const view = (name: string, kind: string, ...sides: string[]) => ({ name, kind, sides });

const CATALOG = {
  warnDpi: 150,
  minDpi: 75,
  templates: [
    {
      id: 'mug-1',
      name: 'Mug',
      productType: 'mug',
      sides: [side('left', ['around']), side('around', ['left'], 'front')],
      views: [view('left', 'angle', 'left', 'around'), view('front', 'angle', 'around')],
      colors: [{ name: 'White', hex: '#ffffff', baseUrls: {} }],
    },
    {
      id: 'tee-2',
      name: 'Basic Tee',
      productType: 'T-Shirt',
      sides: [side('front'), side('back'), side('left-sleeve')],
      views: [
        view('front', 'angle', 'front', 'left-sleeve'),
        view('back', 'angle', 'back'),
        view('left-sleeve', 'angle', 'left-sleeve'),
        view('collar', 'detail', 'front'),
        view('front-worn', 'scene', 'front', 'left-sleeve'),
        view('back-worn', 'scene', 'back'),
      ],
      colors: [
        { name: 'White', hex: '#ffffff', baseUrls: {} },
        { name: 'Black', hex: '#1a1a1a', baseUrls: {} },
      ],
    },
  ],
};

const DESIGN = {
  id: 'd1',
  name: 'moon.png',
  status: 'ready',
  error: '',
  width: 3000,
  height: 3000,
  previewUrl: 'http://files/moon',
};

const PLACEMENT = {
  side: 'front',
  designId: 'd1',
  centerXMm: 150,
  centerYMm: 200,
  widthMm: 300,
  rotationDegrees: 0,
};

const render = (kind: string, color: string, status: string, error = '', view = 'front') => ({
  kind,
  side: kind === 'print' ? 'front' : '',
  view: kind === 'print' ? '' : view,
  color,
  status,
  error,
  url: status === 'done' ? `http://files/${kind}` : '',
});

const revision = (id: string, ...renders: ReturnType<typeof render>[]) => ({
  id,
  templateId: 'tee-2',
  placements: [
    {
      ...PLACEMENT,
      dpi: 254,
      art: { name: 'moon.png', width: 3000, height: 3000, previewUrl: 'http://files/moon' },
    },
  ],
  renders,
});
const READY = revision('r1', render('mockup', 'Black', 'done'), render('print', '', 'done'));

const variant = (color: string) => ({
  id: color,
  sku: color,
  color,
  size: 'M',
  baseCost: null,
  retailPrice: null,
  archived: false,
});
const PRODUCT = {
  id: 'p1',
  version: 1,
  title: 'Moon Tee',
  description: '',
  productType: 't-shirt',
  preferredPartnerId: null,
  currency: 'USD',
  status: 'active',
  approvedDesignRevisionId: null as string | null,
  variants: [variant('black')],
  createdAt: '2026-12-01T00:00:00Z',
  updatedAt: '2026-12-01T00:00:00Z',
};

describe('design tab', () => {
  let backend: HttpTestingController;
  let harness: RouterTestingHarness;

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
    TestBed.inject(TokenStorageService).setToken(fakeJwt({ user_id: 7, active_tenant_id: 't1' }));
  });

  afterEach(() => {
    backend.verify();
    localStorage.clear();
  });

  const root = () => harness.routeNativeElement!;
  const text = () => (root().textContent ?? '').replace(/\s+/g, ' ');
  const settle = async () => {
    // Not whenStable: the pictures of the stage never load here.
    for (let round = 0; round < 3; round++) {
      await new Promise((resolve) => setTimeout(resolve));
      harness.detectChanges();
    }
  };
  const next = (method: string, path: string): Promise<TestRequest> =>
    vi.waitFor(
      () => backend.expectOne((r) => r.method === method && r.url.endsWith(path)),
      // Longer than one poll.
      { timeout: 4000 },
    );
  const answer = async (method: string, path: string, body: object) => {
    const request = await next(method, path);
    request.flush(body);
    await settle();
    return request.request;
  };
  const button = (label: string) =>
    [...root().querySelectorAll('button')].find(
      (item) => (item.getAttribute('aria-label') ?? item.textContent?.trim()) === label,
    )!;
  const click = async (label: string) => {
    button(label).click();
    await settle();
  };
  const input = (label: string) =>
    [...root().querySelectorAll('label')]
      .find((item) => item.textContent?.trim().startsWith(label))!
      .querySelector('input')!;
  const type = async (label: string, value: string) => {
    input(label).value = value;
    input(label).dispatchEvent(new Event('change'));
    await settle();
  };

  const open = async ({
    product = PRODUCT,
    saved = undefined as ReturnType<typeof revision> | undefined,
    mayEdit = true,
    designsAway = false,
    page = [DESIGN] as object[],
  } = {}) => {
    harness = await RouterTestingHarness.create(
      '/t/t1/backoffice/products/p1?storeId=s1&tab=design',
    );
    (await next('POST', '/permissions:check')).flush({ allowed: mayEdit });
    (await next('GET', '/partners')).flush({});
    await answer('POST', '/graphql', { data: { product } });
    (await next('GET', '/mockup/v1/templates')).flush(CATALOG);
    const revisions = await next('GET', '/mockup/v1/revisions');
    expect(revisions.request.params.get('product_id')).toBe('p1');
    revisions.flush({ revisions: saved ? [saved] : [] });
    const designs = await next('GET', '/design/v1/designs');
    if (designsAway) designs.flush({}, { status: 503, statusText: 'Unavailable' });
    else designs.flush({ designs: page });
    await settle();
  };

  it('places a design, generates the images and approves them', async () => {
    await open();
    // The template of the product type, not the first one.
    expect(button('Front')).toBeTruthy();
    expect(button('Generate').disabled).toBe(true);
    await click('moon.png');
    expect(input('Width').value).toBe('300');
    expect(text()).toContain('254 DPI. Good for printing.');
    expect(button('Approve').disabled).toBe(true);

    button('Generate').click();
    const created = await answer('POST', '/design/v1/revisions', { revisionId: 'r1' });
    expect(created.body).toEqual({
      tenantId: 't1',
      storeId: 's1',
      productId: 'p1',
      templateId: 'tee-2',
      placements: [PLACEMENT],
    });
    await answer('GET', '/mockup/v1/revisions/r1', revision('r1'));
    const queued = [render('mockup', 'Black', 'queued'), render('print', '', 'running')];
    const rendered = await answer('POST', '/revisions/r1:render', revision('r1', ...queued));
    expect(rendered.body.colors).toEqual(['Black']);
    expect(rendered.body.views).toEqual(['front', 'front-worn']);
    expect(text()).toContain('Making images: 0 of 2 ready…');
    expect(text()).toContain('Wait until all images are ready.');

    await answer(
      'GET',
      '/revisions/r1',
      revision('r1', render('mockup', 'Black', 'failed', 'storage is away'), queued[1]),
    );
    expect(text()).toContain('Making images: 1 of 2 ready…');
    await answer(
      'GET',
      '/revisions/r1',
      revision('r1', render('mockup', 'Black', 'failed', 'storage is away'), READY.renders[1]),
    );
    expect(text()).toContain('storage is away');
    expect(button('Approve').disabled).toBe(true);
    button('Try again').click();
    // The placement did not change, so there is no other revision.
    const worn = render('mockup', 'Black', 'done', '', 'front-worn');
    await answer('POST', '/revisions/r1:render', revision('r1', ...READY.renders, worn));
    expect(root().querySelector('img[alt="Mockup front in Black"]')).toBeTruthy();
    expect(root().querySelector('img[alt="Mockup front worn in Black"]')).toBeTruthy();
    expect(text()).toContain('Black, front worn');

    button('Approve').click();
    const approval = await answer('POST', '/graphql', {
      data: { product: { ...PRODUCT, approvedDesignRevisionId: 'r1' } },
    });
    expect(approval.body.query).toContain('approveProductDesign');
    expect(approval.body.variables).toEqual({ id: 'p1', revisionId: 'r1' });
    expect(text()).toContain('Approved');
    expect(button('Approve')).toBeUndefined();
    // It waits for two rounds of asking for the state, 2 seconds each.
  }, 15_000);

  it('makes the chosen photos of a print on the sleeve', async () => {
    await open();
    const boxes = () =>
      [...root().querySelectorAll<HTMLInputElement>('input[type=checkbox]')].map(
        (box) =>
          `${box.closest('label')!.textContent!.trim()}${box.checked ? ' x' : ''}${box.disabled ? ' fixed' : ''}`,
      );
    expect(boxes()).toEqual([]);
    await click('Left sleeve');
    await click('moon.png');
    // Its own photo is always made, and a photo of another side is not offered.
    expect(boxes()).toEqual(['Front', 'Left sleeve x fixed', 'Front worn x']);
    await click('Front');
    await click('moon.png');
    expect(boxes()).toEqual(['Front x fixed', 'Left sleeve x fixed', 'Collar', 'Front worn x']);
    for (const label of ['Collar', 'Front worn']) {
      input(label).click();
      await settle();
    }

    button('Generate').click();
    const created = await answer('POST', '/design/v1/revisions', { revisionId: 'r1' });
    expect(created.body.placements.map((placed: { side: string }) => placed.side)).toEqual([
      'left-sleeve',
      'front',
    ]);
    const saved = {
      ...revision('r1'),
      placements: created.body.placements.map((placed: object) => ({
        ...placed,
        art: READY.placements[0].art,
      })),
    };
    await answer('GET', '/mockup/v1/revisions/r1', saved);
    const made = ['front', 'left-sleeve', 'collar'];
    const rendered = await answer('POST', '/revisions/r1:render', {
      ...saved,
      renders: made.map((name) => render('mockup', 'Black', 'done', '', name)),
    });
    expect(rendered.body.views).toEqual(made);
    // One more photo of the same placement can be added later.
    expect(boxes()).toEqual([
      'Front x fixed',
      'Left sleeve x fixed',
      'Collar x fixed',
      'Front worn',
    ]);
  });

  it('refuses two prints that share a part of the product', async () => {
    await open({ product: { ...PRODUCT, productType: 'mug' } });
    await click('moon.png');
    await click('Around');
    expect(text()).toContain('This place shares a part of the product with: left.');
    expect(button('moon.png').disabled).toBe(true);
    expect(button('Upload PNG').disabled).toBe(true);
    await click('Left');
    await click('Remove from this side');
    await click('Around');
    await click('moon.png');
    expect(input('Width').value).toBe('300');
  });

  it('asks for new images after a change and warns about the print', async () => {
    await open({ product: { ...PRODUCT, approvedDesignRevisionId: 'r1' }, saved: READY });
    expect(text()).toContain('Approved');

    await type('Width', '900');
    expect(text()).toContain('84 DPI. The print may look soft; 150 DPI or more is better.');
    expect(text()).toContain('What is outside will not be printed.');
    expect(text()).toContain('New orders still print the design that was approved before.');
    expect(text()).toContain('These images show the placement before your last changes.');
    expect(button('Approve').disabled).toBe(true);

    await type('Width', '1200');
    expect(text()).toContain('63 DPI is too low to print.');
    await type('Center from the left', '-700');
    expect(text()).toContain('The design is outside the print area.');
    expect(button('Generate').disabled).toBe(true);

    await click('Fit');
    expect(text()).toContain('Approved');
    await type('Rotation', '');
    expect(text()).toContain('Approved');
  });

  it('uploads a file, without giving the token to the storage', async () => {
    await open({ page: [] });
    expect(text()).toContain('Upload a PNG with a transparent background');
    const choose = async (file: File) => {
      const chooser = root().querySelector<HTMLInputElement>('input[type=file]')!;
      Object.defineProperty(chooser, 'files', { value: [file], configurable: true });
      Object.defineProperty(chooser, 'value', { value: '', writable: true, configurable: true });
      chooser.dispatchEvent(new Event('change'));
      await settle();
    };
    await choose(new File(['x'], 'cat.jpg', { type: 'image/jpeg' }));
    expect(text()).toContain('Choose a PNG file.');

    const file = new File(['png'], 'moon.png', { type: 'image/png' });
    await choose(file);
    const created = await answer('POST', '/designs', {
      design: { ...DESIGN, status: 'uploading' },
      uploadUrl: 'http://files/upload',
    });
    expect(created.headers.has('Authorization')).toBe(true);
    expect(created.body).toEqual({
      tenantId: 't1',
      storeId: 's1',
      name: 'moon.png',
      sizeBytes: 3,
    });
    const sent = await next('PUT', '/upload');
    expect(sent.request.headers.has('Authorization')).toBe(false);
    expect(sent.request.headers.get('Content-Type')).toBe('image/png');
    expect(sent.request.body).toBe(file);
    sent.flush('');
    await answer('POST', '/designs/d1:complete', { ...DESIGN, status: 'checking' });
    expect(text()).toContain('Uploading and checking the file…');
    await answer('GET', '/designs/d1', DESIGN);
    await answer('GET', '/design/v1/designs', { designs: [DESIGN] });
    expect(input('Width').value).toBe('300');

    await choose(file);
    await answer('POST', '/designs', { design: DESIGN, uploadUrl: 'http://files/upload' });
    (await next('PUT', '/upload')).flush('');
    await answer('POST', '/designs/d1:complete', {
      ...DESIGN,
      status: 'rejected',
      error: 'the image is animated',
    });
    await answer('GET', '/design/v1/designs', { designs: [DESIGN] });
    expect(text()).toContain('moon.png: the image is animated');
  });

  it('still shows and approves the images while the design service is away', async () => {
    await open({ saved: READY, designsAway: true });
    expect(input('Width').value).toBe('300');
    expect(button('Approve').disabled).toBe(false);
    button('Try again').click();
    const again = await next('GET', '/design/v1/designs');
    again.flush({ designs: [DESIGN] });
    await settle();
    expect(button('moon.png')).toBeTruthy();
  });

  it('names the colors without a photo', async () => {
    const variants = [variant('black'), variant('Pink')];
    await open({ product: { ...PRODUCT, variants }, saved: READY });
    expect(text()).toContain('Basic Tee has no photo in Pink.');
    button('Approve').click();
    await answer('POST', '/graphql', {
      errors: [{ message: 'no photo in Pink', extensions: { code: 'FAILED_PRECONDITION' } }],
    });
    expect(root().querySelector('[role=alert]')?.textContent).toContain('no photo in Pink');
  });

  it('only shows the design to somebody who may not edit', async () => {
    await open({ saved: READY, mayEdit: false });
    expect(input('Width').disabled).toBe(true);
    for (const label of ['Upload PNG', 'Generate', 'Approve', 'Fit', 'moon.png']) {
      expect(button(label)).toBeUndefined();
    }
    expect(button('Print file: front')).toBeTruthy();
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
    (await next('POST', '/permissions:check')).flush({ allowed: false });
    await answer('POST', '/graphql', { data: { order } });
    const files = (url: string) => ({ files: [{ side: 'front', url }] });
    // One request for both lines.
    await answer('GET', '/revisions/r1/print-files', files('http://files/old'));
    expect(text()).toContain('No print file');

    const opened: string[] = [];
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
      this: HTMLAnchorElement,
    ) {
      opened.push(this.href);
    });
    button('Download the print file of Tee, front').click();
    await answer('GET', '/revisions/r1/print-files', files('http://files/new'));
    expect(opened).toEqual(['http://files/new']);
    vi.restoreAllMocks();
  });
});
