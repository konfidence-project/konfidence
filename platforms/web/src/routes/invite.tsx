import { createFileRoute } from "@tanstack/react-router";
import { InvitePage } from "../features/invite/invite";

export const Route = createFileRoute("/invite")({ component: InvitePage });
