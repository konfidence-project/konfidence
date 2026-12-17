import type { Transport } from "@connectrpc/connect";
import { TransportProvider } from "@connectrpc/connect-query";
import { i18n } from "@lingui/core";
import { I18nProvider } from "@lingui/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createRouter, RouterProvider, type RouterHistory } from "@tanstack/react-router";
import { useState } from "react";
import { I18nProvider as AriaI18nProvider } from "react-aria-components";
import { messages } from "./locales/en/messages.po";
import { routeTree } from "./routeTree.gen";

i18n.load("en", messages);
i18n.activate("en");

function createAppRouter(history?: RouterHistory) {
  return createRouter({ routeTree, history });
}

declare module "@tanstack/react-router" {
  interface Register {
    router: ReturnType<typeof createAppRouter>;
  }
}

export function App(props: { transport: Transport; history?: RouterHistory }) {
  // A new client and router per App keep tests apart. State holds them across renders.
  const [queryClient] = useState(
    () =>
      new QueryClient({
        defaultOptions: { queries: { retry: false, refetchOnWindowFocus: false } },
      }),
  );
  const [router] = useState(() => createAppRouter(props.history));

  return (
    <I18nProvider i18n={i18n}>
      <TransportProvider transport={props.transport}>
        <QueryClientProvider client={queryClient}>
          {/* React Aria otherwise speaks the language of the browser inside an English page. */}
          <AriaI18nProvider locale="en">
            <RouterProvider router={router} />
          </AriaI18nProvider>
        </QueryClientProvider>
      </TransportProvider>
    </I18nProvider>
  );
}
