import { Checkbox, CheckboxGroup, FieldError, Label } from "react-aria-components";
import { Icon } from "./Icon";

export type CheckItem = {
  id: string;
  name: string;
  detail?: string;
  // Text on the right of the row.
  trailing?: string;
  isDisabled?: boolean;
};

export function CheckList(props: {
  label: string;
  items: CheckItem[];
  value: string[];
  onChange: (ids: string[]) => void;
  error?: string;
}) {
  return (
    <CheckboxGroup
      value={props.value}
      onChange={props.onChange}
      isInvalid={props.error !== undefined}
      validationBehavior="aria"
      className="flex flex-col gap-2"
    >
      <Label className="text-body-strong text-text-primary">{props.label}</Label>
      <div className="flex flex-col gap-1">
        {props.items.map((item) => (
          <Checkbox
            key={item.id}
            value={item.id}
            isDisabled={item.isDisabled}
            // The name of the checkbox is the name of the row alone, not its detail.
            aria-label={item.name}
            className="group flex cursor-default flex-wrap items-center gap-x-3 gap-y-1 rounded-md px-3 py-3 data-[focus-visible]:outline-2 data-[focus-visible]:-outline-offset-2 data-[focus-visible]:outline-border-focus data-[selected]:bg-surface-selection"
          >
            <span className="flex size-4 shrink-0 items-center justify-center rounded-xs border border-border-strong text-text-on-accent group-data-[selected]:border-accent-primary group-data-[selected]:bg-accent-primary">
              <Icon name="check" className="size-3 opacity-0 group-data-[selected]:opacity-100" />
            </span>
            <span className="text-compact-strong text-text-primary group-data-[selected]:text-text-selection">
              {item.name}
            </span>
            {item.detail === undefined ? null : (
              <span className="min-w-0 flex-1 text-compact-regular text-text-secondary max-sm:order-last max-sm:basis-full max-sm:pl-7">
                {item.detail}
              </span>
            )}
            {item.trailing === undefined ? null : (
              <span className="ml-auto shrink-0 text-meta-regular text-text-secondary">
                {item.trailing}
              </span>
            )}
          </Checkbox>
        ))}
      </div>
      <FieldError className="text-meta-regular text-status-error-fg">{props.error}</FieldError>
    </CheckboxGroup>
  );
}
