import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { vi } from 'vitest';

import { fakeJwt } from '../../../../../testing/jwt';
import { authInterceptor } from '../../../../core/http/auth.interceptor';
import { TokenStorageService } from '../../../../core/storage/token-storage.service';
import {
  CATALOG,
  DESIGN,
  PRODUCT,
  READY,
  driver,
  render,
  revision,
  variant,
} from '../design.testing';
import type { DesignDocument } from './core/document';
import { editorRoutes } from './editor.routes';

const NO_DRAFT = { templateId: '', document: '', number: '0', revisionId: '', designs: [] };
const DRAFT = '/design/v1/drafts/p1';

describe('design editor', () => {
  let backend: HttpTestingController;
  let harness: RouterTestingHarness;
  let page: ReturnType<typeof driver>;

  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({
      providers: [
        provideRouter([
          {
            path: 't/:tenantId/backoffice/products/:productId/design',
            children: editorRoutes,
          },
          { path: '**', children: [] },
        ]),
        provideHttpClient(withInterceptors([authInterceptor])),
        provideHttpClientTesting(),
      ],
    });
    backend = TestBed.inject(HttpTestingController);
    page = driver(backend, () => harness);
    TestBed.inject(TokenStorageService).setToken(fakeJwt({ user_id: 7, active_tenant_id: 't1' }));
    // jsdom has no canvas, and says so on every call.
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null);
  });

  afterEach(() => {
    backend.verify();
    localStorage.clear();
    vi.restoreAllMocks();
  });

  const open = async ({
    product = PRODUCT,
    saved = undefined as ReturnType<typeof revision> | undefined,
    draft = NO_DRAFT as object,
    mayEdit = true,
    designs = [DESIGN] as object[],
  } = {}) => {
    harness = await RouterTestingHarness.create('/t/t1/backoffice/products/p1/design?storeId=s1');
    (await page.next('POST', '/permissions:check')).flush({ allowed: mayEdit });
    (await page.next('GET', '/partners')).flush({});
    (await page.next('POST', '/graphql')).flush({ data: { product } });
    await page.answer('GET', '/mockup/v1/revisions', { revisions: saved ? [saved] : [] });
    (await page.next('GET', '/mockup/v1/templates')).flush(CATALOG);
    await page.answer('GET', DRAFT, draft);
    await page.answer('GET', '/design/v1/designs', { designs });
  };
  const documentOf = (body: { document: string }) => JSON.parse(body.document) as DesignDocument;
  // The next draft that is saved.
  const saved = async (number: number) => {
    const { body } = await page.answer('PUT', DRAFT, { number: String(number) });
    return { ...body, document: documentOf(body) };
  };
  const rows = () =>
    [...page.root().querySelectorAll('.layers__name')].map((row) => row.textContent?.trim());
  const press = async (key: string, options: KeyboardEventInit = {}) => {
    document.dispatchEvent(new KeyboardEvent('keydown', { key, ...options }));
    await page.settle();
  };
  const changeSide = (name: string) => page.enter('Side', name);
  const boxes = () =>
    [...page.root().querySelectorAll<HTMLInputElement>('.views__choice input')].map(
      (box) =>
        `${box.closest('label')!.textContent!.trim()}${box.checked ? ' x' : ''}${box.disabled ? ' fixed' : ''}`,
    );

  it('adds a picture, saves the draft and generates the images', async () => {
    await open();
    // The template of the product type, not the first one.
    expect(page.input('Product template').value).toBe('tee-2');
    expect(page.button('Generate').disabled).toBe(true);
    await page.click('moon.png');
    expect(page.input('Width').value).toBe('300');
    expect(page.text()).toContain('254 DPI. Good for printing.');

    const first = await saved(1);
    expect(first).toMatchObject({ tenantId: 't1', storeId: 's1', templateId: 'tee-2', number: 0 });
    expect(first.document.places['front'].layers).toMatchObject([
      { type: 'image', designId: 'd1', x: 150, y: 200, width: 300, height: 300, rotation: 0 },
    ]);
    expect(page.text()).toContain('Saved');

    page.button('Generate').click();
    // One picture needs no drawing.
    const published = await page.answer('POST', `${DRAFT}:publish`, { revisionId: 'r1' });
    expect(published.body).toEqual({ tenantId: 't1', storeId: 's1', number: 1, drawn: [] });
    await page.answer('GET', '/mockup/v1/revisions/r1', revision('r1'));
    const failed = revision('r1', render('mockup', 'Black', 'failed', 'storage is away'));
    const started = await page.answer('POST', '/revisions/r1:render', failed);
    expect(started.body.colors).toEqual(['Black']);
    expect(started.body.views).toEqual(['front', 'front-worn']);
    expect(page.text()).toContain('storage is away');

    page.button('Generate').click();
    // The design did not change, so there is no other revision.
    await page.answer('POST', '/revisions/r1:render', READY);
    expect(page.button('Approve').disabled).toBe(false);
    await page.enter('X (mm)', '140');
    expect(page.button('Approve').disabled).toBe(true);
    expect(page.text()).toContain('These images do not show your last changes.');
    await saved(2);
  });

  it('opens what was generated before there were drafts', async () => {
    await open({ product: { ...PRODUCT, approvedDesignRevisionId: 'r1' }, saved: READY });
    expect(rows()).toEqual(['moon']);
    await page.click('Images');
    expect(page.text()).toContain('Approved');
    await page.click('moon');
    expect(page.input('Height').value).toBe('300');
    await press('ArrowRight');
    expect(page.input('X (mm)').value).toBe('151');
    expect(page.text()).not.toContain('Approved');
    // Back at what was approved.
    await press('z', { code: 'KeyZ', ctrlKey: true });
    expect(page.text()).toContain('Approved');
  });

  it('undoes and redoes every step', async () => {
    await open();
    await page.click('moon.png');
    await page.enter('Width', '200');
    await page.enter('Blend mode', 'multiply');
    await press('j', { code: 'KeyJ', ctrlKey: true });
    await press('a', { code: 'KeyA', ctrlKey: true });
    await press('g', { code: 'KeyG', ctrlKey: true });
    const all = ['Group', 'moon copy', 'moon'];
    expect(rows()).toHaveLength(3);
    await press('Delete');
    expect(rows()).toEqual([]);
    for (let step = 0; step < 9; step++) await press('z', { code: 'KeyZ', ctrlKey: true });
    expect(rows()).toEqual([]);
    expect(page.button('Undo').disabled).toBe(true);
    for (let step = 0; step < 5; step++) await press('y', { code: 'KeyY', ctrlKey: true });
    expect(rows()).toHaveLength(all.length);
    await page.click('Add moon');
    expect(rows()).toEqual(['moon']);
    await saved(1);
  });

  it('changes pixels with settings that can be undone', async () => {
    await open();
    await page.click('moon.png');
    await page.click('Add an ellipse');
    await page.enter('Hue', '90');
    await page.enter('Left (%)', '50');
    const front = (await saved(1)).document.places['front'];
    expect(front.layers).toHaveLength(1);
    const [layer] = front.layers;
    // The cropped half is not printed, so the picture has as many pixels for each millimeter.
    expect(layer).toMatchObject({ x: 225, width: 150, height: 300, crop: { left: 0.5, right: 0 } });
    expect(layer).toMatchObject({
      mask: [{ op: 'only', kind: 'ellipse', area: { x: 0.1, y: 0.1, width: 0.8, height: 0.8 } }],
      adjust: { hue: 90, brightness: 0 },
    });
    expect(page.text()).toContain('254 DPI');

    await page.click('Show the whole picture');
    await page.click('Remove the mask');
    await page.click('Original colors');
    const [plain] = (await saved(2)).document.places['front'].layers;
    expect(plain).not.toHaveProperty('crop');
    expect(plain).not.toHaveProperty('mask');
    expect(plain).not.toHaveProperty('adjust');
    expect(plain).toMatchObject({ x: 150, width: 300 });
  });

  it('never overwrites what somebody else saved', async () => {
    await open();
    await page.click('moon.png');
    const refuse = async () => {
      const request = await page.next('PUT', DRAFT);
      request.flush({ message: 'changed' }, { status: 409, statusText: 'Conflict' });
      await page.settle();
    };
    await refuse();
    expect(page.text()).toContain('This design was changed in another window');

    page.button('Keep mine').click();
    await page.answer('GET', DRAFT, { ...NO_DRAFT, number: '4' });
    expect((await saved(5)).number).toBe(4);
    expect(page.text()).not.toContain('changed in another window');

    await press('ArrowDown');
    await refuse();
    const other: DesignDocument = { version: 1, places: {} };
    page.button('Load the other one').click();
    await page.settle();
    await page.answer('GET', '/mockup/v1/revisions', {});
    (await page.next('GET', '/mockup/v1/templates')).flush(CATALOG);
    await page.answer('GET', DRAFT, {
      ...NO_DRAFT,
      number: '6',
      templateId: 'mug-1',
      document: JSON.stringify(other),
    });
    expect(rows()).toEqual([]);
    expect(page.input('Product template').value).toBe('mug-1');
  });

  it('saves before the page is left, and asks when it cannot', async () => {
    await open();
    await page.click('moon.png');
    const ask = vi.spyOn(window, 'confirm').mockReturnValue(false);
    const router = TestBed.inject(Router);
    let leaving = router.navigateByUrl('/elsewhere');
    (await page.next('PUT', DRAFT)).flush({}, { status: 503, statusText: 'Unavailable' });
    expect(await leaving).toBe(false);
    expect(ask).toHaveBeenCalledOnce();

    leaving = router.navigateByUrl('/elsewhere');
    (await page.next('PUT', DRAFT)).flush({ number: '1' });
    expect(await leaving).toBe(true);
    expect(ask).toHaveBeenCalledOnce();
  });

  it('refuses what cannot be printed', async () => {
    await open({ product: { ...PRODUCT, productType: 'mug' } });
    await page.click('moon.png');
    await page.enter('Width', '1200');
    expect(page.text()).toContain('63 DPI is too low to print.');
    expect(page.text()).toContain('“moon” on the left has 63 DPI.');
    expect(page.button('Generate').disabled).toBe(true);
    await page.click('Fit to the print area');
    await page.enter('X (mm)', '-200');
    expect(page.text()).toContain('The design on the left is outside the print area.');
    await page.click('Fit to the print area');
    expect(page.button('Generate').disabled).toBe(false);

    await changeSide('around');
    expect(page.text()).toContain('This place shares a part of the product with: left.');
    expect(page.button('moon.png').disabled).toBe(true);
    expect(page.button('Upload a picture').disabled).toBe(true);
    await saved(1);
  });

  it('offers the photos that show a design', async () => {
    await open();
    expect(boxes().every((box) => box.endsWith('fixed') && !box.includes(' x'))).toBe(true);
    await changeSide('left-sleeve');
    await page.click('moon.png');
    expect(boxes()).toEqual([
      'Front',
      'Back fixed',
      'Left sleeve x fixed',
      'Collar fixed',
      'Front worn x',
      'Back worn fixed',
    ]);
    await changeSide('front');
    await page.click('moon.png');
    for (const label of ['Collar', 'Front worn']) {
      page.input(label).click();
      await page.settle();
    }
    expect(boxes()).toEqual([
      'Front x fixed',
      'Back fixed',
      'Left sleeve x fixed',
      'Collar x',
      'Front worn',
      'Back worn fixed',
    ]);
    await saved(1);
  });

  it('uploads a file, without giving the token to the storage', async () => {
    await open({ designs: [] });
    expect(page.text()).toContain('Upload a PNG of at most 50 MB');
    const choose = async (file: File) => {
      const chooser = page.root().querySelector<HTMLInputElement>('input[type=file]')!;
      Object.defineProperty(chooser, 'files', { value: [file], configurable: true });
      Object.defineProperty(chooser, 'value', { value: '', writable: true, configurable: true });
      chooser.dispatchEvent(new Event('change'));
      await page.settle();
    };
    await choose(new File(['x'], 'cat.gif', { type: 'image/gif' }));
    expect(page.text()).toContain('Choose a PNG, JPEG, WebP or PSD file.');

    const file = new File(['png'], 'moon.png', { type: 'image/png' });
    await choose(file);
    const created = await page.answer('POST', '/designs', {
      design: { ...DESIGN, status: 'uploading' },
      uploadUrl: 'http://files/upload',
    });
    expect(created.headers.has('Authorization')).toBe(true);
    expect(created.body).toEqual({
      tenantId: 't1',
      storeId: 's1',
      name: 'moon.png',
      sizeBytes: 3,
      drawn: false,
    });
    const sent = await page.next('PUT', '/upload');
    expect(sent.request.headers.has('Authorization')).toBe(false);
    expect(sent.request.headers.get('Content-Type')).toBe('image/png');
    expect(sent.request.body).toBe(file);
    sent.flush('');
    await page.answer('POST', '/designs/d1:complete', { ...DESIGN, status: 'checking' });
    expect(page.text()).toContain('Uploading and checking the file…');
    await page.answer('GET', '/designs/d1', DESIGN);
    await page.answer('GET', '/design/v1/designs', { designs: [DESIGN] });
    expect(rows()).toEqual(['moon']);
    await saved(1);

    await choose(file);
    await page.answer('POST', '/designs', { design: DESIGN, uploadUrl: 'http://files/upload' });
    (await page.next('PUT', '/upload')).flush('');
    await page.answer('POST', '/designs/d1:complete', {
      ...DESIGN,
      status: 'rejected',
      error: 'the image is animated',
    });
    expect(page.text()).toContain('moon.png: the image is animated');
  });

  it('names the colors without a photo', async () => {
    const variants = [variant('black'), variant('Pink')];
    await open({ product: { ...PRODUCT, variants }, saved: READY });
    await page.click('Images');
    expect(page.text()).toContain('Basic Tee has no photo in Pink.');
  });

  it('changes nothing for somebody who may not edit', async () => {
    await open({ saved: READY, mayEdit: false });
    await page.click('moon');
    expect(page.input('Width').disabled).toBe(true);
    await press('ArrowRight');
    await press('Delete');
    expect(rows()).toEqual(['moon']);
    expect(page.button('Generate')).toBeUndefined();
    expect(page.button('moon.png').disabled).toBe(true);
  });
});
