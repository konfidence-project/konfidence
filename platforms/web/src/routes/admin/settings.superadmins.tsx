import { createFileRoute } from "@tanstack/react-router";
import { SuperadminsPage } from "../../features/superadmins/superadmins";

export const Route = createFileRoute("/admin/settings/superadmins")({
  component: SuperadminsPage,
});
