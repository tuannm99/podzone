import {
  AcceptInvitePage,
  ApiError,
  apiFetch,
  AuthProvider,
  CancelDeletionPage,
  ErrorBoundary,
  ForgotPasswordPage,
  LocaleProvider,
  MyAccountPage,
  NewWorkspacePage,
  OidcCallbackPage,
  ResetPasswordPage,
  SignedOutPage,
  SignUpPage,
  useAuth,
  WorkspacesPage,
} from "@metap/platform-ui";
import { Alert, ToastProvider } from "@metap/ui";
import { useQuery } from "@tanstack/react-query";
import { lazy, Suspense, type ReactNode } from "react";
import { Outlet, Route, Routes } from "react-router-dom";
import { atHost, baseDomain } from "./address";
import { Loading } from "./Loading";
import { AccountFrame } from "./pages/AccountFrame";
import { LoginPage } from "./pages/LoginPage";
import { NoWorkspacePage } from "./pages/NoWorkspacePage";
import { PublicFrame, WayOut } from "./pages/PublicPage";
import { ToLogin } from "./pages/ToLogin";
import { CartPage } from "./shop/CartPage";
import { CheckoutPage } from "./shop/CheckoutPage";
import { OrderStatusPage } from "./shop/OrderStatusPage";
import { ShopPage, ShopProductPage } from "./shop/ShopPages";
import { useText } from "./useText";

const Backoffice = lazy(() => import("./Backoffice"));
const BlankProducts = lazy(() => import("./blanks/BlankProducts"));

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

export function App() {
  const text = useText();
  const { data: place, error } = usePlace();
  if (error) return <Alert variant="destructive">{text("failed")}</Alert>;
  if (place === undefined) return <Loading />;
  return (
    // The people of a workspace sign in at the base address. The page for blank products has accounts of its own.
    <AuthProvider accountsUrl={place === "workspace" ? atHost(baseDomain, "") : undefined}>
      <LocaleProvider>
        <ErrorBoundary>
          <Suspense fallback={<Loading />}>
            <Pages place={place} />
          </Suspense>
        </ErrorBoundary>
      </LocaleProvider>
    </AuthProvider>
  );
}

function Pages({ place }: { place: Place }) {
  if (place === "workspace") return <WorkspacePages />;
  if (place === "blank products") return <PlatformPages />;
  return window.location.hostname === baseDomain ? <BasePages /> : <NoWorkspacePage />;
}

/** Where people sign in, and choose or make a workspace. */
function BasePages() {
  const text = useText();
  const signUp = (
    <WayOut ask={text("noAccount")} to="/signup">
      {text("createAccount")}
    </WayOut>
  );
  const signIn = (
    <WayOut ask={text("haveAccount")} to="/login">
      {text("signIn")}
    </WayOut>
  );
  return (
    <Routes>
      <Route element={<Framed links={signUp} />}>
        <Route path="/login" element={<LoginPage company={false} />} />
      </Route>
      <Route element={<Framed links={signIn} />}>
        <Route path="/signup" element={<SignUpPage />} />
      </Route>
      <Route element={<Framed />}>
        <Route path="/signup/verify" element={<AcceptInvitePage signingUp />} />
        <Route path="/forgot-password" element={<ForgotPasswordPage />} />
        <Route path="/reset-password" element={<ResetPasswordPage />} />
        <Route path="/signed-out" element={<SignedOutPage />} />
        {/* The address of a workspace that waits to be deleted is none any more, and the link says which it is. */}
        <Route path="/cancel-deletion" element={<CancelDeletionPage />} />
        <Route element={<SignedIn />}>
          <Route path="/workspaces/new" element={<NewWorkspacePage baseDomain={baseDomain} />} />
          <Route path="*" element={<WorkspacesPage baseDomain={baseDomain} />} />
        </Route>
      </Route>
      <Route element={<SignedIn />}>
        <Route
          path="/account/security"
          element={
            <AccountFrame>
              <MyAccountPage />
            </AccountFrame>
          }
        />
      </Route>
    </Routes>
  );
}

function SignedIn() {
  const { status } = useAuth();
  if (status === "unknown") return <Loading />;
  return status === "authenticated" ? <Outlet /> : <ToLogin />;
}

/** The shell of the other pages shows its own messages. Two would show each one twice. */
function Framed({ links }: { links?: ReactNode }) {
  return (
    <ToastProvider>
      <PublicFrame links={links}>
        <Outlet />
      </PublicFrame>
    </ToastProvider>
  );
}

const accountPages = (
  <Route element={<Framed />}>
    <Route path="/login" element={<LoginPage hint={window.location.hostname} />} />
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
