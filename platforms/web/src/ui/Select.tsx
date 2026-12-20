import {
  Button,
  FieldError,
  Label,
  ListBox,
  ListBoxItem,
  Popover,
  Select as AriaSelect,
  SelectValue,
} from "react-aria-components";
import { Icon } from "./Icon";

export type Option = { id: string; label: string; isDisabled?: boolean };

export const triggerClass =
  "flex h-10 w-full items-center justify-between gap-2 rounded-md border border-border-strong bg-surface-default px-3 text-left text-body-regular text-text-primary focus-visible:outline-2 focus-visible:-outline-offset-1 focus-visible:outline-border-focus data-[disabled]:border-border-default data-[disabled]:bg-surface-subtle data-[disabled]:text-text-secondary group-data-[invalid]:border-status-error-solid";

export const popoverClass =
  "w-(--trigger-width) overflow-auto rounded-md border border-border-subtle bg-surface-default shadow-md";

export const optionClass =
  "flex cursor-default items-center gap-2 px-3 py-2 text-body-regular text-text-primary outline-none data-[disabled]:text-text-disabled data-[focused]:bg-surface-subtle data-[selected]:text-compact-strong";

export function Select(props: {
  label: string;
  options: Option[];
  value: string | null;
  onChange: (id: string) => void;
  error?: string;
  isDisabled?: boolean;
  placeholder?: string;
}) {
  return (
    <AriaSelect
      selectedKey={props.value}
      onSelectionChange={(key) => {
        if (key !== null) props.onChange(String(key));
      }}
      isDisabled={props.isDisabled}
      isInvalid={props.error !== undefined}
      placeholder={props.placeholder}
      validationBehavior="aria"
      className="group flex flex-col gap-1"
    >
      <Label className="text-compact-strong text-text-primary">{props.label}</Label>
      <Button className={triggerClass}>
        <SelectValue className="min-w-0 truncate data-[placeholder]:text-text-disabled" />
        <Icon name="chevronDown" className="size-4" />
      </Button>
      <FieldError className="text-meta-regular text-status-error-fg">{props.error}</FieldError>
      <Popover className={popoverClass}>
        <ListBox className="outline-none">
          {props.options.map((option) => (
            <ListBoxItem
              key={option.id}
              id={option.id}
              textValue={option.label}
              isDisabled={option.isDisabled}
              className={optionClass}
            >
              {option.label}
            </ListBoxItem>
          ))}
        </ListBox>
      </Popover>
    </AriaSelect>
  );
}
