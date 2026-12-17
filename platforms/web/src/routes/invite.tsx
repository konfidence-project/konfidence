import { createFileRoute } from "@tanstack/react-router";
import { EntryLayout } from "../ui/EntryLayout";

// P4 gives this page its content (D-649). Until then, the invite link of an organisation opens
// the empty layout instead of an error.
export const Route = createFileRoute("/invite")({ component: () => <EntryLayout /> });
