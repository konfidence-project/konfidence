import { createFileRoute } from "@tanstack/react-router";
import { MemberReset } from "../features/invite/memberReset";
import { ResetPage } from "../features/setup/reset";

// A feature never imports another one, so this route joins the reset of a superadmin and of a member.
export const Route = createFileRoute("/reset")({
  component: () => (
    <ResetPage
      memberReset={(token, isCurrent) => <MemberReset token={token} isCurrent={isCurrent} />}
    />
  ),
});
