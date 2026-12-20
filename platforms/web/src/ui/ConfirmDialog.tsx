import { useLingui } from "@lingui/react/macro";
import type { ReactNode } from "react";
import { Button } from "./Button";
import { Dialog } from "./Dialog";

// A dialog with one action and "Cancel". The caller closes it in both callbacks.
export function ConfirmDialog(props: {
  title: string;
  children?: ReactNode;
  actionLabel: string;
  onConfirm: () => void;
  onCancel: () => void;
  isPending?: boolean;
}) {
  const { t } = useLingui();
  return (
    <Dialog title={props.title} onClose={props.onCancel}>
      {props.children}
      <div className="flex justify-end gap-2">
        <Button variant="secondary" onPress={props.onCancel}>
          {t`Cancel`}
        </Button>
        <Button isDisabled={props.isPending} onPress={props.onConfirm}>
          {props.actionLabel}
        </Button>
      </div>
    </Dialog>
  );
}
