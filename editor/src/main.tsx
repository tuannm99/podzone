import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { ApiError, ReactRouterNavigationProvider } from "@metap/platform-ui";
import { ToastProvider, TooltipProvider } from "@metap/ui";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { BrowserRouter } from "react-router-dom";
import "@metap/ui/style.css";
import "./index.css";
import { App } from "./App";
import { loadKernels } from "./worker/kernels";

// Shadows are blurred in the page.
void loadKernels();

// `pnpm dev:alone`: a store in this browser takes the place of the server. No part of a build.
if (import.meta.env.MODE === "alone") await (await import("./alone/open")).openShop();

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      // Asking again does not change a refusal.
      retry: (count, error) => !(error instanceof ApiError && error.status < 500) && count < 3,
    },
  },
});

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <TooltipProvider>
      <ToastProvider>
        <QueryClientProvider client={queryClient}>
          <BrowserRouter basename="/editor">
            <ReactRouterNavigationProvider>
              <App />
            </ReactRouterNavigationProvider>
          </BrowserRouter>
        </QueryClientProvider>
      </ToastProvider>
    </TooltipProvider>
  </StrictMode>,
);
