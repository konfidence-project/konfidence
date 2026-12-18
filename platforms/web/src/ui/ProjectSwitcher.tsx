import { useLingui } from "@lingui/react/macro";
import { useState } from "react";
import {
  Button,
  Dialog,
  DialogTrigger,
  Input,
  Label,
  Link,
  Modal,
  ModalOverlay,
  Popover,
  SearchField,
  TextArea,
  TextField,
} from "react-aria-components";
import { Icon } from "./Icon";

export type ProjectChoice = { id: string; name: string; description?: string; href: string };

export type ProjectSwitcherProps = {
  // Absent on a full screen of D-791, where the button says "No project".
  current?: { name: string };
  // One page of the list. The caller searches with the filter `text : "…"` (web spec §5c).
  projects: ProjectChoice[];
  search: string;
  onSearchChange: (search: string) => void;
  isLoading?: boolean;
  onLoadMore?: () => void;
  // `project.create` on the organisation. Without it, "New project" stays hidden.
  canCreate: boolean;
  onCreate: (input: { name: string; description: string }) => Promise<void>;
  createError?: string;
};

const focus =
  "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-border-focus";
const field =
  "w-full rounded-md border border-border-strong bg-surface-default px-3 text-text-primary focus:outline-2 focus:-outline-offset-1 focus:outline-border-focus";

function NewProjectDialog(
  props: Pick<ProjectSwitcherProps, "onCreate" | "createError"> & {
    isOpen: boolean;
    onOpenChange: (isOpen: boolean) => void;
  },
) {
  const { t } = useLingui();
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [isBusy, setBusy] = useState(false);

  return (
    <ModalOverlay
      isOpen={props.isOpen}
      onOpenChange={props.onOpenChange}
      isDismissable
      className="fixed inset-0 z-30 flex items-center justify-center bg-surface-inverse/40 p-4"
    >
      <Modal className="w-full max-w-md rounded-lg border border-border-default bg-surface-default p-4 shadow-md">
        <Dialog aria-label={t`New project`} className="flex flex-col gap-3 outline-none">
          {({ close }) => (
            <form
              className="flex flex-col gap-3"
              onSubmit={(event) => {
                event.preventDefault();
                setBusy(true);
                // The dialog stays open on a failure, so the input survives.
                props
                  .onCreate({ name: name.trim(), description })
                  .then(close, () => undefined)
                  .finally(() => setBusy(false));
              }}
            >
              <h2 className="text-heading-h3 text-text-primary">{t`New project`}</h2>
              <TextField
                value={name}
                onChange={setName}
                isRequired
                autoFocus
                maxLength={100}
                className="flex flex-col gap-1"
              >
                <Label className="text-compact-strong text-text-primary">{t`Name`}</Label>
                <Input className={`h-10 ${field}`} />
              </TextField>
              <TextField
                value={description}
                onChange={setDescription}
                maxLength={500}
                className="flex flex-col gap-1"
              >
                <Label className="text-compact-strong text-text-primary">{t`Description`}</Label>
                <TextArea rows={3} className={`py-2 ${field}`} />
              </TextField>
              {props.createError === undefined ? null : (
                <p role="alert" className="text-meta-regular text-status-error-fg">
                  {props.createError}
                </p>
              )}
              <div className="flex justify-end gap-2">
                <Button
                  slot="close"
                  className={`rounded-md px-4 py-[9px] text-compact-strong text-text-secondary ${focus}`}
                >
                  {t`Cancel`}
                </Button>
                <Button
                  type="submit"
                  isDisabled={isBusy || name.trim() === ""}
                  className={`rounded-md bg-accent-primary px-4 py-[9px] text-compact-strong text-text-on-accent disabled:bg-surface-sunken disabled:text-text-disabled ${focus}`}
                >
                  {t`Create project`}
                </Button>
              </div>
            </form>
          )}
        </Dialog>
      </Modal>
    </ModalOverlay>
  );
}

// The menu of the top bar that names the current project and opens another (D-788). It lists
// one page and searches; it never lists every project.
export function ProjectSwitcher(props: ProjectSwitcherProps) {
  const { t } = useLingui();
  // The dialog lives beside the popover, because the popover unmounts its content when it closes.
  const [isCreating, setCreating] = useState(false);
  return (
    <>
      <DialogTrigger>
        <Button
          aria-label={t`Project`}
          className={`flex h-8 min-w-0 max-w-full items-center gap-2 rounded-md border border-border-default bg-surface-subtle pr-2.5 pl-3 text-compact-strong text-text-primary sm:max-w-64 ${focus}`}
        >
          <span className="truncate">{props.current?.name ?? t`No project`}</span>
          <Icon name="chevronDown" className="size-3.5 text-text-secondary" />
        </Button>
        <Popover
          placement="bottom start"
          className="w-[min(340px,calc(100vw-2rem))] rounded-md border border-border-subtle bg-surface-default p-1.5 shadow-md"
        >
          <Dialog aria-label={t`Switch project`} className="flex flex-col gap-0.5 outline-none">
            {({ close }) => (
              <>
                <SearchField
                  aria-label={t`Search projects`}
                  value={props.search}
                  onChange={props.onSearchChange}
                  autoFocus
                >
                  <Input
                    placeholder={t`Search projects`}
                    className={`h-9 ${field} text-compact-regular`}
                  />
                </SearchField>
                <ul className="flex max-h-80 flex-col overflow-y-auto py-1">
                  {props.projects.map((project) => {
                    const isCurrent = project.name === props.current?.name;
                    return (
                      <li key={project.id}>
                        <Link
                          href={project.href}
                          aria-current={isCurrent ? "true" : undefined}
                          className={`flex items-center gap-2 rounded-sm px-2.5 py-2 ${
                            isCurrent ? "bg-surface-selection" : "hover:bg-surface-subtle"
                          } ${focus}`}
                        >
                          <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                            <span
                              className={`text-compact-strong wrap-anywhere ${
                                isCurrent ? "text-text-selection" : "text-text-primary"
                              }`}
                            >
                              {project.name}
                            </span>
                            {project.description ? (
                              <span className="text-meta-regular wrap-anywhere text-text-secondary">
                                {project.description}
                              </span>
                            ) : null}
                          </span>
                          {isCurrent ? (
                            <Icon name="check" className="size-3.5 text-text-selection" />
                          ) : null}
                        </Link>
                      </li>
                    );
                  })}
                </ul>
                {props.projects.length === 0 && !props.isLoading ? (
                  <p className="px-3 py-2 text-compact-regular text-text-secondary">
                    {t`No project found`}
                  </p>
                ) : null}
                {props.onLoadMore === undefined ? null : (
                  <Button
                    onPress={props.onLoadMore}
                    isDisabled={props.isLoading}
                    className={`rounded-md px-3 py-2 text-left text-compact-regular text-text-link ${focus}`}
                  >
                    {t`Show more`}
                  </Button>
                )}
                {props.canCreate ? (
                  <Button
                    onPress={() => {
                      close();
                      setCreating(true);
                    }}
                    className={`flex items-center gap-2 border-t border-border-subtle px-2.5 pt-2.5 pb-1.5 text-left text-compact-strong text-text-primary ${focus}`}
                  >
                    <Icon name="plus" className="size-3.5 text-text-secondary" />
                    {t`New project`}
                  </Button>
                ) : null}
              </>
            )}
          </Dialog>
        </Popover>
      </DialogTrigger>
      {/* Mounted only while open, so each opening starts with an empty form. */}
      {isCreating ? (
        <NewProjectDialog
          isOpen
          onOpenChange={setCreating}
          onCreate={props.onCreate}
          createError={props.createError}
        />
      ) : null}
    </>
  );
}
