import { createFileRoute } from "@tanstack/react-router";
import { MissingRoute } from "../../features/session/session";

export const Route = createFileRoute("/admin/$")({
  component: MissingRoute,
});
