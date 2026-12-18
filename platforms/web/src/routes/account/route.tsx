import { createFileRoute } from "@tanstack/react-router";
import { AccountGuard } from "../../features/session/session";

export const Route = createFileRoute("/account")({
  component: AccountGuard,
});
