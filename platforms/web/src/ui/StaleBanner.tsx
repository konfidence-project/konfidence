import { useLingui } from "@lingui/react/macro";
import { Alert } from "./Alert";
import { Button } from "./Button";

// The form keeps its input while the banner shows. Reload is the only way to the new state (web spec §9j).
export function StaleBanner(props: { onReload: () => void }) {
  const { t } = useLingui();
  return (
    <Alert tone="warning">
      <div className="flex items-center justify-between gap-4">
        <span>{t`Changed by someone else`}</span>
        <Button variant="secondary" onPress={props.onReload}>
          {t`Reload`}
        </Button>
      </div>
    </Alert>
  );
}
