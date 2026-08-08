import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { BrowserRouter } from "react-router";
import "./index.css";
import { App } from "./App";
import { ApiError } from "./api/client";

/**
 * Retries transport failures but never a request the server answered.
 *
 * TanStack Query's default retries every failure three times with backoff.
 * That is right for a dropped connection and wrong for a 404: the answer
 * will not change, and the delay turns "this Asset does not exist" into
 * several seconds of apparent hang before the not-found state appears. A
 * stale deep link is the common case for that, so it is worth getting right.
 *
 * 4xx means the request was understood and refused, so it is surfaced
 * immediately. 5xx and network errors are still worth another go.
 *
 * This was invisible to the component tests, which set `retry: false` to
 * keep failure paths fast — the browser tests are what exercise the real
 * client configuration.
 */
const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: (failureCount, error) => {
        if (error instanceof ApiError && error.status >= 400 && error.status < 500) {
          return false;
        }
        return failureCount < 3;
      },
    },
  },
});

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <App />
      </BrowserRouter>
    </QueryClientProvider>
  </StrictMode>,
);
