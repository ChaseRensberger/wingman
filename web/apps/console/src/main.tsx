import { IconContext } from "@phosphor-icons/react";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider } from "@tanstack/react-router";
import "./globals.css";
import { router } from "./router";
import { ThemeProvider } from "@wingman/core/components/theme-provider";
import { ToastProvider } from "@wingman/core/components/core/toast";
import { AppToaster } from "./components/app-toaster";
import { DaemonConnectionProvider } from "./components/daemon-connection";
import { toastManager } from "./lib/toast";
import { queryClient } from "./lib/query-client";

async function main() {
  createRoot(document.getElementById("root")!).render(
    <StrictMode>
      <IconContext.Provider value={{ "aria-hidden": true, size: 16, weight: "regular" }}>
        <ThemeProvider>
          <ToastProvider toastManager={toastManager}>
            <QueryClientProvider client={queryClient}>
              <DaemonConnectionProvider>
                <RouterProvider router={router} />
              </DaemonConnectionProvider>
            </QueryClientProvider>
            <AppToaster />
          </ToastProvider>
        </ThemeProvider>
      </IconContext.Provider>
    </StrictMode>,
  );
}

main().catch((err) => {
  console.error("Bootstrap failed:", err);
  const message = document.createElement("div");
  message.style.padding = "2rem";
  message.textContent = `Failed to start: ${String(err)}`;
  document.body.replaceChildren(message);
});
