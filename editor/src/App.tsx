import { AuthProvider, i18n, LocaleProvider } from "@metap/platform-ui";
import { Spinner } from "@metap/ui";
import { useSignals } from "@preact/signals-react/runtime";
import { lazy, Suspense } from "react";
import { Navigate, Route, Routes } from "react-router-dom";
import { setLanguage, vietnamese } from "./texts";

// Each of the two has the whole editor, but nobody needs both.
const ProductPage = lazy(() =>
  import("./store/ProductPage").then(({ ProductPage }) => ({ default: ProductPage })),
);
const GuestPage = lazy(() =>
  import("./guest/GuestPage").then(({ GuestPage }) => ({ default: GuestPage })),
);
const TakeOverPage = lazy(() =>
  import("./guest/TakeOverPage").then(({ TakeOverPage }) => ({ default: TakeOverPage })),
);

setLanguage(i18n.language);
i18n.on("languageChanged", setLanguage);

export function App() {
  return (
    <AuthProvider>
      <LocaleProvider>
        <Pages />
      </LocaleProvider>
    </AuthProvider>
  );
}

function Pages() {
  useSignals();
  // So that everything below is drawn again in the other language.
  void vietnamese.value;
  return (
    <Suspense fallback={<Spinner />}>
      <Routes>
        <Route path="/products/:id" element={<ProductPage />} />
        <Route path="/try" element={<GuestPage />} />
        <Route path="/take-over" element={<TakeOverPage />} />
        <Route path="*" element={<Navigate to="/try" replace />} />
      </Routes>
    </Suspense>
  );
}
