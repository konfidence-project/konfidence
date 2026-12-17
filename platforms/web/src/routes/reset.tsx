import { createFileRoute } from "@tanstack/react-router";
import { ResetPage } from "../features/setup/reset";

export const Route = createFileRoute("/reset")({
  component: ResetPage,
});
