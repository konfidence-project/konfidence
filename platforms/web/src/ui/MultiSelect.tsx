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
import { optionClass, popoverClass, triggerClass, type Option } from "./Select";

export function MultiSelect(props: {
  label: string;
  options: Option[];
  value: string[];
  onChange: (ids: string[]) => void;
  error?: string;
  isDisabled?: boolean;
  placeholder?: string;
}) {
  return (
    <AriaSelect
      selectionMode="multiple"
      value={props.value}
      onChange={(keys) => props.onChange(keys.map(String))}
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
