import { useLocation, useRouter } from "@tanstack/react-router";
import { useCallback, useEffect, useRef, useState } from "react";

// The token comes from the fragment once and then lives in memory only. The router location
// carries it, window.location never is read, and the token goes into request bodies and nowhere
// else (web spec §9a, D-618). A new link opened in this tab replaces the token. The replace of the
// history entry drops the fragment and re-renders with an empty one, which must not clear it.
// isCurrent tells a call whether its answer still belongs to the open link. The caller passes its
// own path, which the replace leaves without a fragment.
export function useLinkToken(path: string): {
  token: string;
  isCurrent: (sent: string) => boolean;
} {
  const fragment = useLocation({ select: (location) => location.hash.replace(/^#/, "") });
  const router = useRouter();
  const [token, setToken] = useState(fragment);
  const [seenFragment, setSeenFragment] = useState(fragment);
  if (fragment !== seenFragment) {
    setSeenFragment(fragment);
    if (fragment !== "") setToken(fragment);
  }
  const latest = useRef(token);
  useEffect(() => {
    latest.current = token;
  }, [token]);
  useEffect(() => {
    if (fragment === "") return;
    router.history.replace(path);
  }, [fragment, router, path]);
  const isCurrent = useCallback((sent: string) => latest.current === sent, []);
  return { token, isCurrent };
}
