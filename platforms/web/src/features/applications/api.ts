import type { MessageInitShape } from "@bufbuild/protobuf";
import { createClient } from "@connectrpc/connect";
import { createConnectQueryKey, useTransport } from "@connectrpc/connect-query";
import { useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";
import {
  ApplicationService,
  SourceKind,
  SourceRole,
  type Application,
  type ApplicationSchema,
} from "kden-api/konfidence/application/v1alpha1/application_service_pb";
import {
  LandscapeService,
  type Landscape,
  type LandscapeGroup,
} from "kden-api/konfidence/landscape/v1alpha1/landscape_service_pb";
import {
  RepositoryService,
  type Credential,
  type Repository,
  ScanStatus,
} from "kden-api/konfidence/repository/v1alpha1/repository_service_pb";
import { useEffect, useMemo, useState } from "react";
import { useCurrentProject } from "../session/session";
import type { DraftBody } from "./draftBody";

// The reads of the wizard follow every page of the API (web spec §9l.3), so a list is complete
// before a person picks from it.
const pageSize = 100;

async function allPages<Item>(
  read: (pageToken: string) => Promise<{ items: Item[]; next: string }>,
): Promise<Item[]> {
  const items: Item[] = [];
  let token = "";
  do {
    const page = await read(token);
    items.push(...page.items);
    token = page.next;
  } while (token !== "");
  return items;
}

export function useAllLandscapes() {
  const transport = useTransport();
  const { project } = useCurrentProject();
  const organisationId = project.organisationId;
  return useQuery({
    queryKey: ["wizard", "landscapes", organisationId],
    queryFn: () => {
      const client = createClient(LandscapeService, transport);
      return allPages<Landscape>(async (pageToken) => {
        const page = await client.listLandscapes({ organisationId, pageSize, pageToken });
        return { items: page.landscapes, next: page.nextPageToken };
      });
    },
  });
}

export function useAllLandscapeGroups() {
  const transport = useTransport();
  const { project } = useCurrentProject();
  const organisationId = project.organisationId;
  return useQuery({
    queryKey: ["wizard", "landscape-groups", organisationId],
    queryFn: () => {
      const client = createClient(LandscapeService, transport);
      return allPages<LandscapeGroup>(async (pageToken) => {
        const page = await client.listLandscapeGroups({ organisationId, pageSize, pageToken });
        return { items: page.landscapeGroups, next: page.nextPageToken };
      });
    },
  });
}

export function useAllRepositories() {
  const transport = useTransport();
  const { project } = useCurrentProject();
  const { organisationId, id: projectId } = project;
  return useQuery({
    queryKey: ["wizard", "repositories", projectId],
    queryFn: () => {
      const client = createClient(RepositoryService, transport);
      return allPages<Repository>(async (pageToken) => {
        const page = await client.listRepositories({
          organisationId,
          projectId,
          pageSize,
          pageToken,
        });
        return { items: page.repositories, next: page.nextPageToken };
      });
    },
  });
}

export function useAllCredentials() {
  const transport = useTransport();
  const { project } = useCurrentProject();
  const { organisationId, id: projectId } = project;
  return useQuery({
    queryKey: ["wizard", "credentials", projectId],
    queryFn: () => {
      const client = createClient(RepositoryService, transport);
      return allPages<Credential>(async (pageToken) => {
        const page = await client.listCredentials({
          organisationId,
          projectId,
          pageSize,
          pageToken,
        });
        return { items: page.credentials, next: page.nextPageToken };
      });
    },
  });
}

// The Applications page shows the draft row and the overview shows the application, so each change
// of either invalidates both reads.
export function invalidateApplications(queryClient: QueryClient): Promise<unknown> {
  return Promise.all([
    queryClient.invalidateQueries({
      queryKey: createConnectQueryKey({
        schema: ApplicationService.method.listApplications,
        cardinality: undefined,
      }),
    }),
    queryClient.invalidateQueries({
      queryKey: createConnectQueryKey({
        schema: ApplicationService.method.getApplication,
        cardinality: undefined,
      }),
    }),
  ]);
}

export function invalidateRepositories(queryClient: QueryClient): Promise<unknown> {
  return Promise.all([
    queryClient.invalidateQueries({ queryKey: ["wizard", "repositories"] }),
    queryClient.invalidateQueries({
      queryKey: createConnectQueryKey({
        schema: RepositoryService.method.listRepositories,
        cardinality: undefined,
      }),
    }),
  ]);
}

export function invalidateCredentials(queryClient: QueryClient): Promise<unknown> {
  return Promise.all([
    queryClient.invalidateQueries({ queryKey: ["wizard", "credentials"] }),
    queryClient.invalidateQueries({
      queryKey: createConnectQueryKey({
        schema: RepositoryService.method.listCredentials,
        cardinality: undefined,
      }),
    }),
  ]);
}

// The application of the create, from a draft that passed every step.
export function applicationOf(draft: DraftBody): MessageInitShape<typeof ApplicationSchema> {
  return {
    name: draft.application.name,
    description: draft.application.description,
    sources: draft.sources.map((source) => ({
      role: source.role === "CHART" ? SourceRole.CHART : SourceRole.VALUES,
      kind: SourceKind.GIT,
      repositoryId: source.repositoryId,
      ref:
        source.ref.kind === "BRANCH"
          ? { case: "branch" as const, value: source.ref.value }
          : { case: "tagPattern" as const, value: source.ref.value },
      paths: source.paths,
    })),
    graph: {
      rings: draft.graph.rings.map((ring) => ({
        name: ring.name,
        landscapeGroupIds: ring.groupIds,
        landscapeIds: ring.landscapeIds,
      })),
      edges: draft.graph.edges.map((edge) => ({ fromRing: edge.from, toRing: edge.to })),
    },
  };
}

// True while a source of the application shows SCANNING (web spec §9p).
export function isScanning(application: Application): boolean {
  return application.sources.some((source) => source.scanState?.status === ScanStatus.SCANNING);
}

const scanPollInterval = 5000;

// Reads the application again every 5 s while a source scans, and stops afterwards (web spec §9p).
export function useScanPolling(application: Application, refetch: () => Promise<unknown>): void {
  const scanning = isScanning(application);
  useEffect(() => {
    if (!scanning) return;
    const timer = setInterval(() => void refetch(), scanPollInterval);
    return () => clearInterval(timer);
  }, [scanning, refetch]);
}

// "Scan now": one ScanRepository per distinct repository of the sources (D-1027). The button stays
// disabled while the calls run and while a source scans.
export function useScanNow(application: Application, refetch: () => Promise<unknown>) {
  const transport = useTransport();
  const queryClient = useQueryClient();
  const { project } = useCurrentProject();
  const client = useMemo(() => createClient(RepositoryService, transport), [transport]);
  const [running, setRunning] = useState(false);
  const [failed, setFailed] = useState(false);
  const repositoryIds = [...new Set(application.sources.map((source) => source.repositoryId))];

  async function scan() {
    setRunning(true);
    setFailed(false);
    try {
      await Promise.all(
        repositoryIds.map((repositoryId) =>
          client.scanRepository({
            organisationId: project.organisationId,
            projectId: project.id,
            repositoryId,
          }),
        ),
      );
    } catch {
      setFailed(true);
    }
    try {
      await Promise.all([refetch(), invalidateRepositories(queryClient)]);
    } finally {
      setRunning(false);
    }
  }

  return {
    scan,
    failed,
    disabled: running || isScanning(application) || repositoryIds.length === 0,
  };
}
