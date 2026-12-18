import { createFileRoute } from "@tanstack/react-router";
import { SignInPage } from "../../features/settings/settings";

export const Route = createFileRoute("/$slug/settings/sign-in")({
  component: SignInPage,
});
