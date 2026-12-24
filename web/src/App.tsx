import {
  AcceptInvitePage,
  ApiError,
  apiFetch,
  AuthProvider,
  CancelDeletionPage,
  ErrorBoundary,
  ForgotPasswordPage,
  LocaleProvider,
  OidcCallbackPage,
  ResetPasswordPage,
} from "@metap/platform-ui";
import { Alert, ToastProvider } from "@metap/ui";
import { useQuery } from "@tanstack/react-query";
import { lazy, Suspense } from "react";
import { Outlet, Route, Routes } from "react-router-dom";
import { Loading } from "./Loading";
import { LoginPage } from "./pages/LoginPage";
import { OpenWorkspacePage } from "./pages/OpenWorkspacePage";
import { SignUpPage } from "./pages/SignUpPage";
import { VerifySignUpPage } from "./pages/VerifySignUpPage";
import { CartPage } from "./shop/CartPage";
import { CheckoutPage } from "./shop/CheckoutPage";
import { OrderStatusPage } from "./shop/OrderStatusPage";
import { ShopPage, ShopProductPage } from "./shop/ShopPages";
import { useText } from "./useText";

const Backoffice = lazy(() => import("./Backoffice"));

export function App() {
  return (
    <AuthProvider>
      <LocaleProvider>
        <ErrorBoundary>
          <Pages />
        </ErrorBoundary>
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
        await apiFetch("/public/workspace");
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
      {/* The address of a workspace that waits to be deleted is none any more, and the link says which it is. */}
      <Route path="/cancel-deletion" element={<CancelDeletionPage />} />
      {/* The mails of metap link here, as it knows one address only. The page passes the link on. */}
      <Route path="*" element={<OpenWorkspacePage />} />
    </Routes>
  );
}

function WorkspacePages() {
  return (
    <Suspense fallback={<Loading />}>
      <Routes>
        <Route path="/shop/:shop" element={<ShopPage />} />
        <Route path="/shop/:shop/cart" element={<CartPage />} />
        <Route path="/shop/:shop/:product" element={<ShopProductPage />} />
        <Route path="/checkout/:key" element={<CheckoutPage />} />
        <Route path="/order/:key" element={<OrderStatusPage />} />
        {/* The shell of the backoffice shows its own messages. Two would show each one twice. */}
        <Route element={<WithMessages />}>
          <Route path="/login" element={<LoginPage />} />
          <Route path="/forgot-password" element={<ForgotPasswordPage />} />
          <Route path="/reset-password" element={<ResetPasswordPage />} />
          <Route path="/accept-invite" element={<AcceptInvitePage />} />
          <Route path="/cancel-deletion" element={<CancelDeletionPage />} />
          <Route path="/auth/oidc/callback" element={<OidcCallbackPage />} />
        </Route>
        <Route path="*" element={<Backoffice />} />
      </Routes>
    </Suspense>
  );
}

function WithMessages() {
  return (
    <ToastProvider>
      <Outlet />
    </ToastProvider>
  );
}
