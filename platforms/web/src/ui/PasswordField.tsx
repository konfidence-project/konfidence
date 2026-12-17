import { useState } from "react";
import { useLingui } from "@lingui/react/macro";
import {
  Button,
  FieldError,
  Input,
  Label,
  TextField as AriaTextField,
} from "react-aria-components";
import { inputClass } from "./TextField";

export function PasswordField(props: {
  label: string;
  value: string;
  onChange: (value: string) => void;
  onBlur?: () => void;
  autoComplete?: string;
  error?: string;
  isDisabled?: boolean;
}) {
  const { t } = useLingui();
  const [shown, setShown] = useState(false);
  return (
    <AriaTextField
      value={props.value}
      onChange={props.onChange}
      onBlur={props.onBlur}
      type={shown && !props.isDisabled ? "text" : "password"}
      autoComplete={props.autoComplete}
      isDisabled={props.isDisabled}
      isInvalid={props.error !== undefined}
      validationBehavior="aria"
      className="flex flex-col gap-1"
    >
      <Label className="text-compact-strong text-text-primary">{props.label}</Label>
      <div className="relative">
        {/* A shown password is plain text to the browser, so no spell checker may read it. */}
        <Input
          spellCheck={false}
          autoCorrect="off"
          autoCapitalize="none"
          className={`${inputClass} pr-16 text-body-regular`}
        />
        <Button
          onPress={() => setShown((s) => !s)}
          isDisabled={props.isDisabled}
          className="absolute inset-y-0 right-3 text-compact-regular text-text-link focus-visible:outline-2 focus-visible:outline-border-focus disabled:text-text-disabled"
        >
          {shown ? t`Hide` : t`Show`}
        </Button>
      </div>
      <FieldError className="text-meta-regular text-status-error-fg">{props.error}</FieldError>
    </AriaTextField>
  );
}
