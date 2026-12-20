import type { JsonObject } from "@bufbuild/protobuf";

// The body of a draft (web spec §9l.1). It never holds the secret of a credential (D-837).

export type DraftRef = {
  kind: "BRANCH" | "TAG_PATTERN";
  value: string;
};

export type DraftSource = {
  role: "CHART" | "VALUES";
  // The form the person typed, without a scheme or with one.
  url: string;
  // Empty until the repository exists.
  repositoryId: string;
  // Empty for a public repository.
  credentialId: string;
  ref: DraftRef;
  paths: string[];
};

export type DraftRing = {
  name: string;
  groupIds: string[];
  landscapeIds: string[];
};

export type DraftEdge = {
  from: string;
  to: string;
};

export type DraftBody = {
  version: 1;
  application: { name: string; description: string };
  sources: DraftSource[];
  // Only the targets that sit in no ring (D-839).
  landscapes: { groupIds: string[]; landscapeIds: string[] };
  graph: { rings: DraftRing[]; edges: DraftEdge[] };
};

export function emptySource(role: DraftSource["role"] = "CHART"): DraftSource {
  return {
    role,
    url: "",
    repositoryId: "",
    credentialId: "",
    ref: { kind: "BRANCH", value: "" },
    paths: [],
  };
}

export function emptyDraft(): DraftBody {
  return {
    version: 1,
    application: { name: "", description: "" },
    sources: [emptySource("CHART")],
    landscapes: { groupIds: [], landscapeIds: [] },
    graph: { rings: [], edges: [] },
  };
}

function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function strings(value: unknown): string[] | undefined {
  if (!Array.isArray(value)) return undefined;
  return value.every((item) => typeof item === "string") ? [...(value as string[])] : undefined;
}

function readSource(value: unknown): DraftSource | undefined {
  if (!isObject(value)) return undefined;
  const { role, url, repositoryId, credentialId, ref, paths } = value;
  if (role !== "CHART" && role !== "VALUES") return undefined;
  if (typeof url !== "string" || typeof repositoryId !== "string") return undefined;
  if (typeof credentialId !== "string") return undefined;
  if (!isObject(ref) || typeof ref.value !== "string") return undefined;
  if (ref.kind !== "BRANCH" && ref.kind !== "TAG_PATTERN") return undefined;
  const readPaths = strings(paths);
  if (!readPaths) return undefined;
  return {
    role,
    url,
    repositoryId,
    credentialId,
    ref: { kind: ref.kind, value: ref.value },
    paths: readPaths,
  };
}

function readRing(value: unknown): DraftRing | undefined {
  if (!isObject(value) || typeof value.name !== "string") return undefined;
  const groupIds = strings(value.groupIds);
  const landscapeIds = strings(value.landscapeIds);
  if (!groupIds || !landscapeIds) return undefined;
  return { name: value.name, groupIds, landscapeIds };
}

function readEdge(value: unknown): DraftEdge | undefined {
  if (!isObject(value) || typeof value.from !== "string" || typeof value.to !== "string") {
    return undefined;
  }
  return { from: value.from, to: value.to };
}

function readList<T>(value: unknown, read: (item: unknown) => T | undefined): T[] | undefined {
  if (!Array.isArray(value)) return undefined;
  const result: T[] = [];
  for (const item of value) {
    const item1 = read(item);
    if (item1 === undefined) return undefined;
    result.push(item1);
  }
  return result;
}

// Returns undefined for a body of another version or another shape, which the UI cannot open.
export function readDraft(body: unknown): DraftBody | undefined {
  if (!isObject(body) || body.version !== 1) return undefined;
  const { application, sources, landscapes, graph } = body;
  if (!isObject(application)) return undefined;
  if (typeof application.name !== "string" || typeof application.description !== "string") {
    return undefined;
  }
  const readSources = readList(sources, readSource);
  if (!readSources) return undefined;
  if (!isObject(landscapes) || !isObject(graph)) return undefined;
  const groupIds = strings(landscapes.groupIds);
  const landscapeIds = strings(landscapes.landscapeIds);
  const rings = readList(graph.rings, readRing);
  const edges = readList(graph.edges, readEdge);
  if (!groupIds || !landscapeIds || !rings || !edges) return undefined;
  return {
    version: 1,
    application: { name: application.name, description: application.description },
    sources: readSources,
    landscapes: { groupIds, landscapeIds },
    graph: { rings, edges },
  };
}

export function writeDraft(draft: DraftBody): JsonObject {
  return {
    version: 1,
    application: { name: draft.application.name, description: draft.application.description },
    sources: draft.sources.map((source) => ({
      role: source.role,
      url: source.url,
      repositoryId: source.repositoryId,
      credentialId: source.credentialId,
      ref: { kind: source.ref.kind, value: source.ref.value },
      paths: [...source.paths],
    })),
    landscapes: {
      groupIds: [...draft.landscapes.groupIds],
      landscapeIds: [...draft.landscapes.landscapeIds],
    },
    graph: {
      rings: draft.graph.rings.map((ring) => ({
        name: ring.name,
        groupIds: [...ring.groupIds],
        landscapeIds: [...ring.landscapeIds],
      })),
      edges: draft.graph.edges.map((edge) => ({ from: edge.from, to: edge.to })),
    },
  };
}
