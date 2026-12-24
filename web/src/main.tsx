import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { ApiError, ReactRouterNavigationProvider } from "@metap/platform-ui";
import { ToastProvider, TooltipProvider } from "@metap/ui";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { BrowserRouter } from "react-router-dom";
import "@metap/ui/style.css";
import "./index.css";
import "./texts";
import { App } from "./App";

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      // Asking again does not change a refusal.
      retry: (count, error) => !(error instanceof ApiError && error.status < 500) && count < 3,
    },
  },
});

// After a new version is out, an open page asks for files that are gone. Opening it again helps, once.
window.addEventListener("vite:preloadError", (event) => {
  const last = Number(sessionStorage.getItem("reloaded") ?? 0);
  if (Date.now() - last < 60_000) return;
  sessionStorage.setItem("reloaded", String(Date.now()));
  event.preventDefault();
  window.location.reload();
});

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <TooltipProvider>
      <ToastProvider>
        <QueryClientProvider client={queryClient}>
          <BrowserRouter>
            <ReactRouterNavigationProvider>
              <App />
            </ReactRouterNavigationProvider>
          </BrowserRouter>
        </QueryClientProvider>
      </ToastProvider>
    </TooltipProvider>
  </StrictMode>,
);
