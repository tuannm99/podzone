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
import { PublicFrame } from "./pages/PublicPage";
import { SignUpPage } from "./pages/SignUpPage";
import { VerifySignUpPage } from "./pages/VerifySignUpPage";
import { CartPage } from "./shop/CartPage";
import { CheckoutPage } from "./shop/CheckoutPage";
import { OrderStatusPage } from "./shop/OrderStatusPage";
import { ShopPage, ShopProductPage } from "./shop/ShopPages";
import { useText } from "./useText";

const Backoffice = lazy(() => import("./Backoffice"));
const BlankProducts = lazy(() => import("./blanks/BlankProducts"));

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

type Place = "workspace" | "blank products" | "outside";

/** What the address of this page belongs to. */
function usePlace() {
  return useQuery({
    queryKey: ["is-workspace", window.location.hostname],
    staleTime: Infinity,
    queryFn: async (): Promise<Place> => {
      try {
        const { data } = await apiFetch<{ data: { blankProducts?: boolean } }>("/public/workspace");
        return data.blankProducts ? "blank products" : "workspace";
      } catch (error) {
        if (error instanceof ApiError && error.status === 404) return "outside";
        throw error;
      }
    },
  });
}

function Pages() {
  const text = useText();
  const { data: place, error } = usePlace();
  if (error) return <Alert variant="destructive">{text("failed")}</Alert>;
  if (place === undefined) return <Loading />;
  if (place === "outside") return <PublicPages />;
  return (
    <Suspense fallback={<Loading />}>
      {place === "workspace" ? <WorkspacePages /> : <PlatformPages />}
    </Suspense>
  );
}

/** Outside of a workspace: make one, or go to one. */
function PublicPages() {
  return (
    <Routes>
      <Route path="/signup" element={<SignUpPage />} />
      <Route path="/signup/verify" element={<VerifySignUpPage />} />
      {/* The address of a workspace that waits to be deleted is none any more, and the link says which it is. */}
      <Route
        path="/cancel-deletion"
        element={
          <PublicFrame>
            <CancelDeletionPage />
          </PublicFrame>
        }
      />
      {/* The mails of metap link here, as it knows one address only. The page passes the link on. */}
      <Route path="*" element={<OpenWorkspacePage />} />
    </Routes>
  );
}

/** The shell of the other pages shows its own messages. Two would show each one twice. */
const accountPages = (
  <Route element={<AccountFrame />}>
    <Route path="/login" element={<LoginPage />} />
    <Route path="/forgot-password" element={<ForgotPasswordPage />} />
    <Route path="/reset-password" element={<ResetPasswordPage />} />
    <Route path="/accept-invite" element={<AcceptInvitePage />} />
    <Route path="/cancel-deletion" element={<CancelDeletionPage />} />
    <Route path="/auth/oidc/callback" element={<OidcCallbackPage />} />
  </Route>
);

/** For the people of the platform. Their accounts are none of a workspace. */
function PlatformPages() {
  return (
    <Routes>
      {accountPages}
      <Route path="*" element={<BlankProducts />} />
    </Routes>
  );
}

function WorkspacePages() {
  return (
    <Routes>
      <Route path="/shop/:shop" element={<ShopPage />} />
      <Route path="/shop/:shop/cart" element={<CartPage />} />
      <Route path="/shop/:shop/:product" element={<ShopProductPage />} />
      <Route path="/checkout/:key" element={<CheckoutPage />} />
      <Route path="/order/:key" element={<OrderStatusPage />} />
      {accountPages}
      <Route path="*" element={<Backoffice />} />
    </Routes>
  );
}

function AccountFrame() {
  return (
    <ToastProvider>
      <PublicFrame inWorkspace>
        <Outlet />
      </PublicFrame>
    </ToastProvider>
  );
}
