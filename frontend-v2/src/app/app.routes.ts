import { Routes } from '@angular/router';
import { AdminHomePage } from './features/onboarding/admin-home-page/admin-home-page.component';
import { StoreChooserPage } from './features/onboarding/store-chooser-page/store-chooser-page.component';
import { GoogleCallbackPage } from './features/auth/google-callback-page/google-callback-page.component';
import { ForgotPasswordPage } from './features/auth/forgot-password-page/forgot-password-page.component';
import { LoginPage } from './features/auth/login-page/login-page.component';
import { RegisterPage } from './features/auth/register-page/register-page.component';
import { ResetPasswordPage } from './features/auth/reset-password-page/reset-password-page.component';
import { VerifyEmailPage } from './features/auth/verify-email-page/verify-email-page.component';
import { TenantHomePage } from './features/backoffice/tenant-home-page/tenant-home-page.component';
import { StoreListPage } from './features/backoffice/store-list-page/store-list-page.component';
import { RoutedOrderListPage } from './features/backoffice/routed-order-list-page/routed-order-list-page.component';
import { NewOrderPage } from './features/backoffice/new-order-page/new-order-page.component';
import { OrderListPage } from './features/backoffice/order-list-page/order-list-page.component';
import { OrderPage } from './features/backoffice/order-page/order-page.component';
import { ProductListPage } from './features/backoffice/product-list-page/product-list-page.component';
import { ProductPage } from './features/backoffice/product-page/product-page.component';
import { MembersPage } from './features/members/members-page.component';
import { Shell } from './shell/shell.component';
import { authGuard } from './core/auth/auth.guard';
import { tenantGuard } from './core/auth/tenant.guard';
import { platformAdminGuard } from './core/auth/platform-admin.guard';
import { AdminShell } from './features/admin/admin-shell/admin-shell.component';
import { OnboardingReviewPage } from './features/admin/onboarding-review-page/onboarding-review-page.component';
import { ReadinessDetailPage } from './features/admin/onboarding-review-page/readiness-detail-page/readiness-detail-page.component';
import { OrganizationsPage } from './features/admin/iam/organizations/organizations-page.component';
import { PlatformRolesPage } from './features/admin/iam/platform-roles/platform-roles-page.component';
import { PoliciesPage } from './features/admin/iam/policies/policies-page.component';

// Workspace/store selection are bare screens (no Shell nav/topbar) — they
// run before there's a store context for the Shell's sidebar to be about.
// Backoffice routes (past the handoff, PZEP-0008 M3) are nested under
// Shell — see PZEP-0013.
export const routes: Routes = [
  { path: 'login', component: LoginPage },
  { path: 'register', component: RegisterPage },
  // Mailed links open the last two with a one-time token in the fragment — see PZEP-0023.
  { path: 'forgot-password', component: ForgotPasswordPage },
  { path: 'reset-password', component: ResetPasswordPage },
  { path: 'verify-email', component: VerifyEmailPage },
  // Google sign-in returns here with a one-time code or an error — see PZEP-0022.
  { path: 'auth/google/callback', component: GoogleCallbackPage },
  // Visitors without an account try the design editor — see PZEP-0028.
  {
    path: 'design',
    loadChildren: () =>
      import('./features/backoffice/design/trial/trial.routes').then((file) => file.trialRoutes),
  },
  { path: '', component: AdminHomePage, canActivate: [authGuard] },
  {
    path: 't/:tenantId/stores',
    component: StoreChooserPage,
    canActivate: [authGuard, tenantGuard],
  },
  // The design editor fills the window, and is only loaded when it is opened — see PZEP-0028.
  {
    path: 't/:tenantId/backoffice/products/:productId/design',
    canActivate: [authGuard, tenantGuard],
    loadChildren: () =>
      import('./features/backoffice/design/editor/editor.routes').then((file) => file.editorRoutes),
  },
  {
    path: 't/:tenantId',
    component: Shell,
    canActivate: [authGuard, tenantGuard],
    children: [
      // Minimal Backoffice shell — see PZEP-0011.
      { path: 'backoffice', component: TenantHomePage },
      // First declarative-collection screen — see ADR-0008/PZEP-0012.
      { path: 'backoffice/stores', component: StoreListPage },
      // Products and orders — see PZEP-0025.
      { path: 'backoffice/products', component: ProductListPage },
      { path: 'backoffice/products/new', component: ProductPage },
      { path: 'backoffice/products/:productId', component: ProductPage },
      { path: 'backoffice/orders', component: OrderListPage },
      { path: 'backoffice/orders/new', component: NewOrderPage },
      { path: 'backoffice/orders/:orderId', component: OrderPage },
      // The work of each partner, a declarative-collection screen — see PZEP-0014.
      { path: 'backoffice/fulfillment', component: RoutedOrderListPage },
      // Who is in the workspace — see PZEP-0024.
      { path: 'members', component: MembersPage },
    ],
  },
  // Platform admin console — sibling of t/:tenantId, not nested under it:
  // /admin is not tenant-scoped. See PZEP-0020.
  {
    path: 'admin',
    component: AdminShell,
    canActivate: [authGuard],
    children: [
      { path: '', redirectTo: 'onboarding', pathMatch: 'full' },
      {
        path: 'onboarding',
        component: OnboardingReviewPage,
        canActivate: [platformAdminGuard('store:read_all')],
      },
      {
        path: 'onboarding/:id',
        component: ReadinessDetailPage,
        canActivate: [platformAdminGuard('store:read_all')],
      },
      // IAM section — organizations/platform roles/policies only, all
      // backed by real legacy IAMService REST mappings; a platform-wide
      // "tenant directory" was dropped (no ListTenants-style RPC exists —
      // see PZEP-0020's Open Questions). Gated by platform:manage_roles
      // (existing permission, platform_owner only by default) since IAM
      // management is more sensitive than onboarding review.
      {
        path: 'iam/organizations',
        component: OrganizationsPage,
        canActivate: [platformAdminGuard('platform:manage_roles')],
      },
      {
        path: 'iam/platform-roles',
        component: PlatformRolesPage,
        canActivate: [platformAdminGuard('platform:manage_roles')],
      },
      {
        path: 'iam/policies',
        component: PoliciesPage,
        canActivate: [platformAdminGuard('platform:manage_roles')],
      },
    ],
  },
];
