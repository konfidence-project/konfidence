import { createFileRoute } from "@tanstack/react-router";
import { StartPage } from "../features/start/start";

export const Route = createFileRoute("/")({
  component: StartPage,
});
