import { createFileRoute } from "@tanstack/react-router";
import { SessionGuard } from "../../features/session/session";

export const Route = createFileRoute("/admin")({
  component: SessionGuard,
});
