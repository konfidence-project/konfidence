import { useLingui } from "@lingui/react/macro";
import { useEffect, useState } from "react";
import { Button } from "react-aria-components";

export type SudoIndicatorProps = {
  // The end of sudo mode, from `sudo_expire_time` (web spec §9h).
  expireTime: Date;
  onEnd: () => void;
};

const minute = 60_000;

// Shows "Confirmed · 42 min" while sudo mode lasts, and nothing once it ended.
export function SudoIndicator({ expireTime, onEnd }: SudoIndicatorProps) {
  const { t } = useLingui();
  const [now, setNow] = useState(() => Date.now());

  // Wake up at the next full minute and at the end, so the count stays right without a busy timer.
  useEffect(() => {
    const left = expireTime.getTime() - Date.now();
    if (left <= 0) return;
    const timer = setTimeout(() => setNow(Date.now()), Math.min(left, (left % minute) + 1));
    return () => clearTimeout(timer);
  }, [expireTime, now]);

  const left = expireTime.getTime() - now;
  if (left <= 0) return null;
  const minutes = Math.ceil(left / minute);

  return (
    <div
      role="status"
      className="flex items-center gap-2 rounded-md bg-surface-selection px-3 py-1 text-compact-regular whitespace-nowrap text-text-selection"
    >
      <span>{t`Confirmed · ${minutes} min`}</span>
      <Button
        onPress={onEnd}
        className="rounded-xs text-compact-strong text-text-link focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-border-focus"
      >
        {t`End now`}
      </Button>
    </div>
  );
}
