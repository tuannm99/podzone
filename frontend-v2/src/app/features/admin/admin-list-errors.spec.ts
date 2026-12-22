import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import type { Type } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';

import { OrganizationsPage } from './iam/organizations/organizations-page.component';
import { PoliciesPage } from './iam/policies/policies-page.component';
import { OnboardingReviewPage } from './onboarding-review-page/onboarding-review-page.component';

const pages: { name: string; component: Type<unknown> }[] = [
  { name: 'policies', component: PoliciesPage },
  { name: 'organizations', component: OrganizationsPage },
  { name: 'onboarding review', component: OnboardingReviewPage },
];

describe('admin list pages', () => {
  it.each(pages)('$name shows the message when loading fails', async ({ component }) => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter([{ path: '', component }]),
        provideHttpClient(),
        provideHttpClientTesting(),
      ],
    });
    const harness = await RouterTestingHarness.create('/');
    TestBed.inject(HttpTestingController)
      .expectOne(() => true)
      .flush({ error: 'list unavailable' }, { status: 500, statusText: 'Server Error' });
    await harness.fixture.whenStable();

    expect(harness.routeNativeElement?.textContent).toContain('list unavailable');
  });
});
