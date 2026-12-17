import { createFileRoute } from "@tanstack/react-router";
import { SetupPage } from "../features/setup/setup";

export const Route = createFileRoute("/setup")({
  component: SetupPage,
});
