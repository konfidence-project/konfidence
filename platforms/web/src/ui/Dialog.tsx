import type { ReactNode } from "react";
import { Dialog as AriaDialog, Heading, Modal, ModalOverlay } from "react-aria-components";

export function Dialog(props: {
  title: string;
  onClose: () => void;
  children: ReactNode;
  // Sudo mode must not end by a click beside the dialog.
  dismissable?: boolean;
}) {
  return (
    <ModalOverlay
      isOpen
      isDismissable={props.dismissable ?? true}
      onOpenChange={(open) => {
        if (!open) props.onClose();
      }}
      className="fixed inset-0 z-30 flex items-center justify-center bg-black/40 p-4"
    >
      <Modal className="w-full max-w-md rounded-lg border border-border-subtle bg-surface-default shadow-md">
        <AriaDialog className="flex flex-col gap-4 p-6 outline-none">
          <Heading slot="title" className="text-heading-h3 text-text-primary">
            {props.title}
          </Heading>
          {props.children}
        </AriaDialog>
      </Modal>
    </ModalOverlay>
  );
}
