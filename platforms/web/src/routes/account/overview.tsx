import { createFileRoute } from "@tanstack/react-router";
import { AccountOverviewPage } from "../../features/settings/account";

export const Route = createFileRoute("/account/overview")({
  validateSearch: (search: Record<string, unknown>): { from?: string } =>
    typeof search.from === "string" && search.from !== "" ? { from: search.from } : {},
  component: AccountOverviewPage,
});
