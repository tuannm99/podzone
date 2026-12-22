import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';

import { StoreChooserPage } from './store-chooser-page.component';

const isList = (request: { url: string }) => request.url.endsWith('/onboarding/v1/requests');

describe('StoreChooserPage', () => {
  let backend: HttpTestingController;

  beforeEach(() => {
    localStorage.clear();
    TestBed.configureTestingModule({
      providers: [
        provideRouter([{ path: 't/:tenantId/stores', component: StoreChooserPage }]),
        provideHttpClient(),
        provideHttpClientTesting(),
      ],
    });
    backend = TestBed.inject(HttpTestingController);
  });

  it('loads the stores of the new workspace when only the URL changes', async () => {
    const harness = await RouterTestingHarness.create('/t/tenant-a/stores');
    const first = backend.expectOne(isList);
    expect(first.request.headers.get('X-Tenant-ID')).toBe('tenant-a');
    first.flush({ items: [] });

    await harness.navigateByUrl('/t/tenant-b/stores');
    const second = backend.expectOne(isList);
    expect(second.request.headers.get('X-Tenant-ID')).toBe('tenant-b');
    second.flush({ items: [] });
  });

  it('shows the message when loading fails', async () => {
    const harness = await RouterTestingHarness.create('/t/tenant-a/stores');
    backend
      .expectOne(isList)
      .flush({ message: 'stores unavailable' }, { status: 500, statusText: 'Server Error' });
    await harness.fixture.whenStable();

    expect(harness.routeNativeElement?.textContent).toContain('stores unavailable');
  });
});
