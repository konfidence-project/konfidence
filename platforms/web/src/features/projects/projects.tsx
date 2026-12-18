import {
  createConnectQueryKey,
  useInfiniteQuery,
  useMutation,
  useQuery,
} from "@connectrpc/connect-query";
import { useLingui } from "@lingui/react/macro";
import { useQueryClient } from "@tanstack/react-query";
import { useParams, useRouter } from "@tanstack/react-router";
import { RoleService } from "kden-api/konfidence/access/v1alpha1/role_service_pb";
import { MemberService } from "kden-api/konfidence/member/v1alpha1/member_service_pb";
import {
  ProjectService,
  type ListProjectsResponse,
} from "kden-api/konfidence/project/v1alpha1/project_service_pb";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { Alert } from "../../ui/Alert";
import { Button } from "../../ui/Button";
import { FullScreen } from "../../ui/FullScreen";
import { Link } from "../../ui/Link";
import { useShell } from "../../ui/Page";
import { Progress } from "../../ui/Progress";
import { formatResourceSegment } from "../../ui/resourceSegment";
import { TextField } from "../../ui/TextField";
import { useCurrentProject } from "../session/session";

const pageSize = 50;
const maxName = 100;
const maxDescription = 500;

// The guard has read these already. Without a stale time, a page that mounts would read them again,
// and an inactive page would send a request (web spec §9i).
const cached = { staleTime: Infinity };

export function projectHref(slug: string, name: string, id: string, rest: string): string {
  return `/${slug}/projects/${formatResourceSegment(name, id)}/${rest}`;
}

// The breadcrumbs of a page of the current project (web spec §6). The organisation comes from the
// shell, so a page sends no request for it.
export function useProjectCrumbs(last: string) {
  const shell = useShell();
  const params: { slug?: string } = useParams({ strict: false });
  const slug = params.slug ?? "";
  const { project } = useCurrentProject();
  const organisation = shell.organisations.find((candidate) => candidate.isCurrent)?.name ?? slug;
  return [
    { label: organisation, href: `/${slug}` },
    { label: project.name, href: projectHref(slug, project.name, project.id, "applications") },
    { label: last },
  ];
}

// `/<slug>` (web spec §9d): the landing project, "Select project", or a full screen of D-791.
export function ProjectsPage() {
  const { t } = useLingui();
  const router = useRouter();
  const queryClient = useQueryClient();
  const shell = useShell();
  const params: { slug?: string } = useParams({ strict: false });
  const slug = params.slug ?? "";
  const mine = useQuery(MemberService.method.listMyOrganisations, undefined, cached);
  const organisation = mine.data?.organisations.find((candidate) => candidate.slug === slug);
  const organisationId = organisation?.id ?? "";
  const landing = useQuery(
    ProjectService.method.getLandingProject,
    { organisationId },
    { enabled: organisation !== undefined },
  );
  const landingProject = landing.data?.project;
  const none = landing.isSuccess && landingProject === undefined;
  const access = useQuery(
    RoleService.method.getMyAccess,
    { organisationId },
    { enabled: none, ...cached },
  );
  const listed = useInfiniteQuery(
    ProjectService.method.listProjects,
    { organisationId, pageSize, filter: "", pageToken: "" },
    {
      enabled: none,
      pageParamKey: "pageToken" as const,
      getNextPageParam: (last: ListProjectsResponse) => last.nextPageToken || undefined,
      ...cached,
    },
  );
  const createProject = useMutation(ProjectService.method.createProject);
  // A retry of the same input keeps its request_id, so the core creates the project once.
  const attempt = useRef<{ input: string; requestId: string }>(undefined);
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    if (landingProject === undefined) return;
    router.history.replace(
      projectHref(slug, landingProject.name, landingProject.id, "applications"),
    );
  }, [landingProject, slug, router]);

  const frame = {
    person: shell.person,
    organisations: shell.organisations,
    onLogout: shell.onLogout,
    organisationSettingsHref: shell.organisationSettingsHref,
    accountHref: shell.accountHref,
    topBar: shell.topBar,
  };
  const reads = [mine, landing, ...(none ? [access, listed] : [])];
  const failedRead = reads.find((read) => read.error !== null);
  if (failedRead) {
    return (
      <FullScreen {...frame}>
        <Alert>{t`Something went wrong. Try again.`}</Alert>
        <Button onPress={() => void failedRead.refetch()}>{t`Try again`}</Button>
      </FullScreen>
    );
  }
  if (
    organisation === undefined ||
    landing.isPending ||
    landingProject !== undefined ||
    (none && (access.isPending || listed.isPending))
  ) {
    return (
      <FullScreen {...frame}>
        <Progress label={t`Loading`} />
      </FullScreen>
    );
  }

  const projects = listed.data?.pages.flatMap((page) => page.projects) ?? [];
  if (projects.length > 0) {
    return (
      <FullScreen {...frame}>
        <h1 className="text-heading-h1 text-text-primary">{t`Select project`}</h1>
        <ul className="flex w-full flex-col gap-3 text-left">
          {projects.map((project) => (
            <li
              key={project.id}
              className="flex flex-col gap-1 rounded-lg border border-border-subtle bg-surface-default p-4"
            >
              <Link
                variant="name"
                href={projectHref(slug, project.name, project.id, "applications")}
              >
                {project.name}
              </Link>
              {project.description === "" ? null : (
                <p className="text-body-regular text-text-secondary">{project.description}</p>
              )}
            </li>
          ))}
        </ul>
        {listed.hasNextPage ? (
          <Button variant="secondary" onPress={() => void listed.fetchNextPage()}>
            {t`Show more`}
          </Button>
        ) : null}
      </FullScreen>
    );
  }

  if (!(access.data?.permissions.includes("project.create") ?? false)) {
    return (
      <FullScreen {...frame}>
        <h1 className="text-heading-h1 text-text-primary">{organisation.name}</h1>
        <p className="text-body-regular text-text-secondary">{t`Nothing is shared with you yet`}</p>
      </FullScreen>
    );
  }

  const nameError =
    name.trim() === "" || name.length > maxName
      ? t`Enter a name of 1 to 100 characters.`
      : undefined;
  const descriptionError =
    description.length > maxDescription
      ? t`Enter a description of at most 500 characters.`
      : undefined;
  const invalid = nameError !== undefined || descriptionError !== undefined;

  async function onSubmit(event: FormEvent) {
    event.preventDefault();
    if (invalid || createProject.isPending) return;
    const key = JSON.stringify({ name, description });
    if (attempt.current?.input !== key) {
      attempt.current = { input: key, requestId: crypto.randomUUID() };
    }
    setFailed(false);
    try {
      const created = await createProject.mutateAsync({
        organisationId,
        project: { name, description },
        requestId: attempt.current.requestId,
      });
      attempt.current = undefined;
      await Promise.all([
        queryClient.invalidateQueries({
          queryKey: createConnectQueryKey({
            schema: ProjectService.method.listProjects,
            cardinality: undefined,
          }),
        }),
        queryClient.invalidateQueries({
          queryKey: createConnectQueryKey({
            schema: ProjectService.method.getLandingProject,
            cardinality: undefined,
          }),
        }),
      ]);
      const project = created.project;
      if (project !== undefined) {
        router.history.push(projectHref(slug, project.name, project.id, "applications"));
      }
    } catch {
      setFailed(true);
    }
  }

  return (
    <FullScreen {...frame}>
      <h1 className="text-heading-h1 text-text-primary">
        {t`Create the first project of ${organisation.name}`}
      </h1>
      <form
        onSubmit={(event) => void onSubmit(event)}
        className="flex w-full flex-col gap-4 text-left"
      >
        <TextField
          label={t`Name`}
          value={name}
          onChange={setName}
          error={name === "" ? undefined : nameError}
          autoFocus
        />
        <TextField
          label={t`Description`}
          value={description}
          onChange={setDescription}
          error={descriptionError}
        />
        {failed ? <Alert>{t`The project was not created. Try again.`}</Alert> : null}
        <Button type="submit" isDisabled={invalid || createProject.isPending}>
          {t`Create project`}
        </Button>
      </form>
    </FullScreen>
  );
}
