import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { vi } from 'vitest';

import { fakeJwt } from '../../../../../testing/jwt';
import { authInterceptor } from '../../../../core/http/auth.interceptor';
import { TokenStorageService } from '../../../../core/storage/token-storage.service';
import { ProductListPage } from '../../product-list-page/product-list-page.component';
import { CATALOG, driver } from '../design.testing';
import { emptyDocument, imageLayer, withPlace } from '../editor/core/document';
import { TrialStorage, type TrialPicture, type TrialWork } from './trial-storage';
import { trialRoutes } from './trial.routes';

const HOUR = 60 * 60 * 1000;

// jsdom has no IndexedDB.
class Memory {
  kept: TrialWork | undefined;
  files: TrialPicture[] = [];
  work = async () => this.kept;
  saveWork = async (work: TrialWork) => void (this.kept = structuredClone(work));
  pictures = async () => this.files;
  addPicture = async (picture: TrialPicture) => void this.files.push(picture);
  clear = async () => {
    this.kept = undefined;
    this.files = [];
  };
}

function png(width: number, height: number, name = 'cat.png'): File {
  const head = new DataView(new ArrayBuffer(24));
  [0x89504e47, 0x0d0a1a0a, 13, 0x49484452, width, height].forEach((value, index) =>
    head.setUint32(index * 4, value),
  );
  return new File([head.buffer], name, { type: 'image/png' });
}

describe('trial of the design editor', () => {
  let backend: HttpTestingController;
  let harness: RouterTestingHarness;
  let page: ReturnType<typeof driver>;
  let memory: Memory;

  beforeEach(() => {
    localStorage.clear();
    memory = new Memory();
    TestBed.configureTestingModule({
      providers: [
        provideRouter([
          { path: 'design', children: trialRoutes },
          { path: 't/:tenantId/backoffice/products', component: ProductListPage },
          { path: '**', children: [] },
        ]),
        provideHttpClient(withInterceptors([authInterceptor])),
        provideHttpClientTesting(),
        { provide: TrialStorage, useValue: memory },
      ],
    });
    backend = TestBed.inject(HttpTestingController);
    page = driver(backend, () => harness);
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null);
    URL.createObjectURL = () => 'blob:picture';
    URL.revokeObjectURL = () => undefined;
  });

  afterEach(() => {
    backend.verify();
    localStorage.clear();
    vi.restoreAllMocks();
  });

  const start = async (lifetimeSeconds = 1800) => {
    harness = await RouterTestingHarness.create('/design');
    await page.settle();
    await page.click('Start');
    const asked = await page.answer('POST', '/api/design/v1/guest-sessions', {
      token: 'guest',
      lifetimeSeconds,
    });
    const catalog = await page.answer('GET', '/mockup/v1/templates', CATALOG);
    await page.click('Mug');
    return { asked, catalog };
  };
  const upload = async (file: File) => {
    const input = page.root().querySelector<HTMLInputElement>('input[type=file]')!;
    Object.defineProperty(input, 'files', { value: [file], configurable: true });
    input.dispatchEvent(new Event('change'));
    await page.settle();
  };

  it('designs without an account and without uploading anything', async () => {
    // Somebody is signed in, and that is not used.
    TestBed.inject(TokenStorageService).setToken(fakeJwt({ user_id: 7, active_tenant_id: 't1' }));
    const { asked, catalog } = await start();
    expect(asked.headers.has('Authorization')).toBe(false);
    expect(catalog.headers.get('Authorization')).toBe('Bearer guest');
    expect(page.text()).toContain('30:00');
    expect(page.button('Generate')).toBeUndefined();

    await upload(png(6000, 5000));
    expect(page.text()).toContain('at most 25 million pixels');
    await upload(new File(['not a picture'], 'cat.png', { type: 'image/png' }));
    expect(page.text()).toContain('Choose a PNG file.');
    expect(memory.files).toEqual([]);

    await upload(png(1200, 1200));
    expect(page.text()).toContain('cat.png');
    await vi.waitFor(() => expect(memory.kept?.document.places['left']).toBeDefined(), 3000);
    expect(memory.kept).toMatchObject({ token: 'guest', templateId: 'mug-1', productType: 'mug' });
    expect(memory.files).toHaveLength(1);
  });

  it('stops at the end, keeps the last change and offers an account', async () => {
    await start(2);
    await upload(png(1200, 1200));
    expect(page.text()).toContain('The trial ends in a few minutes.');
    await vi.waitFor(async () => {
      await page.settle();
      expect(page.text()).toContain('The trial is over');
      expect(page.text()).toContain('Read only');
    }, 4000);
    expect(page.button('Upload a picture').disabled).toBe(true);
    expect(memory.kept?.document.places['left'].layers).toHaveLength(1);
    expect(page.root().querySelector('a[href="/register"]')).not.toBeNull();
  });

  const LEFT_BEHIND: TrialWork = {
    token: 'guest',
    endsAt: 0,
    templateId: 'mug-1',
    productType: 'mug',
    name: 'Mug',
    document: withPlace(emptyDocument, 'left', {
      layers: [imageLayer('here', 'cat', { x: 10, y: 10, width: 20, height: 20, rotation: 0 })],
      guides: [],
    }),
  };

  it('goes on after a reload, but not after the end', async () => {
    memory.kept = { ...LEFT_BEHIND, endsAt: Date.now() + HOUR };
    harness = await RouterTestingHarness.create('/design');
    await page.answer('GET', '/mockup/v1/templates', CATALOG);
    expect(page.root().querySelectorAll('.layers__row')).toHaveLength(1);

    memory.kept = { ...LEFT_BEHIND, endsAt: Date.now() - HOUR };
    await harness.navigateByUrl('/elsewhere');
    await harness.navigateByUrl('/design');
    await page.settle();
    expect(page.text()).toContain('Your trial is over. The design “Mug” is in this browser until');
  });

  it('says when an address started too often', async () => {
    harness = await RouterTestingHarness.create('/design');
    await page.settle();
    await page.click('Start');
    (await page.next('POST', '/guest-sessions')).flush({}, { status: 429, statusText: 'Limited' });
    await page.settle();
    expect(page.text()).toContain('Try again in an hour.');
  });

  it('becomes a draft of a store, and a second try goes on where the first one stopped', async () => {
    memory.kept = { ...LEFT_BEHIND, endsAt: Date.now() - HOUR };
    memory.files = [{ id: 'here', name: 'cat.png', width: 9, height: 9, file: new Blob(['x']) }];
    TestBed.inject(TokenStorageService).setToken(fakeJwt({ user_id: 7, active_tenant_id: 't1' }));
    harness = await RouterTestingHarness.create('/t/t1/backoffice/products?storeId=s1');
    for (const check of await vi.waitFor(() => {
      const checks = backend.match((r) => r.url.endsWith('/permissions:check'));
      expect(checks).toHaveLength(1);
      return checks;
    })) {
      check.flush({ allowed: true });
    }
    const products = { items: [], pageInfo: { total: 0, page: 1, pageSize: 20, totalPages: 0 } };
    await page.answer('POST', '/graphql', { data: { products } });
    await page.answer('POST', '/permissions:check', { allowed: true });

    await page.click('Add it to this store');
    const created = await page.answer('POST', '/graphql', { data: { product: { id: 'p9' } } });
    expect(created.body.variables.input).toMatchObject({
      title: 'Mug from my trial',
      productType: 'mug',
    });
    (await page.next('POST', '/design/v1/designs')).flush({}, { status: 503, statusText: 'Away' });
    await page.settle();
    expect(page.text()).toContain('Designs cannot be reached right now.');

    // No second product.
    await page.click('Add it to this store');
    const design = { id: 'd9', status: 'ready' };
    await page.answer('POST', '/design/v1/designs', { design, uploadUrl: 'http://files/put' });
    (await page.next('PUT', '/put')).flush('');
    await page.answer('POST', '/designs/d9:complete', design);
    const { body } = await page.answer('PUT', '/design/v1/drafts/p9', { number: '1' });
    expect(body).toMatchObject({ storeId: 's1', templateId: 'mug-1', number: 0 });
    expect(JSON.parse(body.document).places.left.layers[0].designId).toBe('d9');
    expect(memory.kept).toBeUndefined();
    const { url } = TestBed.inject(Router);
    expect(url).toBe('/t/t1/backoffice/products/p9/design?storeId=s1');
  });
});
