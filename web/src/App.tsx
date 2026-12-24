import {
  AcceptInvitePage,
  AccountSecurityPage,
  ApiError,
  apiFetch,
  AuthProvider,
  ForgotPasswordPage,
  LocaleProvider,
  OidcCallbackPage,
  PoliciesAdminPage,
  ResetPasswordPage,
  RolesAdminPage,
  UsersAdminPage,
  WorkspaceAdminPage,
  type RoleScope,
} from "@metap/platform-ui";
import { Alert, EmptyState } from "@metap/ui";
import { useQuery } from "@tanstack/react-query";
import { Route, Routes } from "react-router-dom";
import { Loading } from "./Loading";
import { ImportOrdersPage } from "./orders/ImportOrdersPage";
import { HandOverPage } from "./partners/HandOverPage";
import { ShippedPage } from "./partners/ShippedPage";
import { SettlePage } from "./partners/SettlePage";
import { OverviewPage } from "./overview/OverviewPage";
import { LoginPage } from "./pages/LoginPage";
import { OpenWorkspacePage } from "./pages/OpenWorkspacePage";
import { EditRecordPage, NewRecordPage, RecordListPage, RecordPage } from "./pages/RecordPages";
import { SignUpPage } from "./pages/SignUpPage";
import { VerifySignUpPage } from "./pages/VerifySignUpPage";
import { ImportProductsPage } from "./products/ImportProductsPage";
import { ReportsPage } from "./reports/ReportsPage";
import { ShopPage, ShopProductPage } from "./shop/ShopPages";
import { Shell } from "./Shell";
import { useText } from "./useText";

export function App() {
  return (
    <AuthProvider>
      <LocaleProvider>
        <Pages />
      </LocaleProvider>
    </AuthProvider>
  );
}

/** Whether the address of this page is one of a workspace. */
function useIsWorkspace() {
  return useQuery({
    queryKey: ["is-workspace", window.location.hostname],
    staleTime: Infinity,
    queryFn: async () => {
      try {
        await apiFetch("/tenant/resolve");
        return true;
      } catch (error) {
        if (error instanceof ApiError && error.status === 404) return false;
        throw error;
      }
    },
  });
}

function Pages() {
  const text = useText();
  const { data: isWorkspace, error } = useIsWorkspace();
  if (error) return <Alert variant="destructive">{text("failed")}</Alert>;
  if (isWorkspace === undefined) return <Loading />;
  return isWorkspace ? <WorkspacePages /> : <PublicPages />;
}

/** Outside of a workspace: make one, or go to one. */
function PublicPages() {
  return (
    <Routes>
      <Route path="/signup" element={<SignUpPage />} />
      <Route path="/signup/verify" element={<VerifySignUpPage />} />
      {/* The mails of metap link here, as it knows one address only. The page passes the link on. */}
      <Route path="*" element={<OpenWorkspacePage />} />
    </Routes>
  );
}

function WorkspacePages() {
  const text = useText();
  const inStore: RoleScope = {
    type: "store",
    entity: "pod.stores",
    displayField: "name",
    title: text("storeRoles"),
    description: text("storeRolesHint"),
    label: text("addStore"),
    roles: ["store_manager", "designer", "operator", "viewer"],
  };
  return (
    <Routes>
      <Route path="/shop/:shop" element={<ShopPage />} />
      <Route path="/shop/:shop/:product" element={<ShopProductPage />} />
      <Route path="/login" element={<LoginPage />} />
      <Route path="/forgot-password" element={<ForgotPasswordPage />} />
      <Route path="/reset-password" element={<ResetPasswordPage />} />
      <Route path="/accept-invite" element={<AcceptInvitePage />} />
      <Route path="/auth/oidc/callback" element={<OidcCallbackPage />} />
      <Route element={<Shell />}>
        <Route index element={<OverviewPage />} />
        <Route path="/import-orders" element={<ImportOrdersPage />} />
        <Route path="/import-products" element={<ImportProductsPage />} />
        <Route path="/settle" element={<SettlePage />} />
        <Route path="/reports" element={<ReportsPage />} />
        <Route path="/tracking" element={<ShippedPage />} />
        <Route path="/hand-over" element={<HandOverPage />} />
        <Route path="/records/:entity" element={<RecordListPage />} />
        <Route path="/records/:entity/new" element={<NewRecordPage />} />
        <Route path="/records/:entity/:id" element={<RecordPage />} />
        <Route path="/records/:entity/:id/edit" element={<EditRecordPage />} />
        <Route path="/admin/users" element={<UsersAdminPage roleScopes={[inStore]} />} />
        <Route path="/admin/roles" element={<RolesAdminPage />} />
        <Route path="/admin/policies" element={<PoliciesAdminPage />} />
        <Route path="/admin/workspace" element={<WorkspaceAdminPage />} />
        <Route path="/account/security" element={<AccountSecurityPage />} />
        <Route path="*" element={<EmptyState title={text("pageNotFound")} />} />
      </Route>
    </Routes>
  );
}
