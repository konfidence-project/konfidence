import type { FastifyInstance } from "fastify";
import { afterAll, beforeAll, describe, expect, test } from "vitest";
import { createKonfidenceApiClient, type KonfidenceApiClient } from "@konfidence/api-client";
import { createMockServer } from "../src/server.js";
import { scenarios } from "../src/fixtures.js";

/* eslint-disable no-magic-numbers -- Contract scenarios use explicit JSON values and remove their two temporary content fixtures. */

const SESSION_COOKIE = "kden-session=mock-session";

describe("typed API client", () => {
  let client: KonfidenceApiClient;
  let server: FastifyInstance;

  beforeAll(async () => {
    server = await createMockServer();
    const address = await server.listen({ host: "127.0.0.1", port: 0 });
    client = createKonfidenceApiClient({
      baseUrl: `${address}/api`,
      headers: { cookie: SESSION_COOKIE },
    });
  });

  afterAll(async () => server.close());

  test("reads projects through the generated contract", async () => {
    const { data, error, response } = await client.request("get", "/v1/projects");

    expect(response.status).toBe(200);
    expect(error).toBeUndefined();
    expect(data?.data).toContainEqual({ id: "payments-platform", name: "Payments Platform" });
  });

  test("returns a typed error response", async () => {
    const anonymousClient = createKonfidenceApiClient({ baseUrl: `${server.listeningOrigin}/api` });
    const { data, error, response } = await anonymousClient.request("get", "/v1/projects");

    expect(response.status).toBe(401);
    expect(data).toBeUndefined();
    expect(error).toEqual({
      error: { code: "401", message: "Authentication required" },
    });
  });

  test("can compare a real fixture promotion vector with its target stage through the contract", async () => {
    const { data: configs } = await client.request(
      "get",
      "/v1/projects/{projectId}/vectorPromotionConfigs",
      { params: { path: { projectId: "payments-platform" } } },
    );
    const [promotion] = configs!.data[0].promotions;
    const { data: stage } = await client.request(
      "get",
      "/v1/projects/{projectId}/landscapes/{landscapeId}/stages/{stageId}",
      {
        params: {
          path: {
            landscapeId: promotion.target.landscape!,
            projectId: "payments-platform",
            stageId: promotion.target.name,
          },
        },
      },
    );
    const { data, response } = await client.request(
      "get",
      "/v1/projects/{projectId}/vectors/diff",
      {
        params: {
          path: { projectId: "payments-platform" },
          query: { left: stage!.targetStageVersion!.vector, right: promotion.vector },
        },
      },
    );
    expect(response.status).toBe(200);
    expect(data?.right).toBe(promotion.vector);
    expect(data?.components.some(({ changeType }) => changeType === "changed")).toBe(true);
  });

  test("does not resolve a stage in a different landscape", async () => {
    const { response } = await client.request(
      "get",
      "/v1/projects/{projectId}/landscapes/{landscapeId}/stages/{stageId}",
      {
        params: {
          path: { landscapeId: "production", projectId: "payments-platform", stageId: "test-eu20" },
        },
      },
    );
    expect(response.status).toBe(404);
  });

  test("compares JSON objects independently of property order and preserves feature names matching object prototypes", async () => {
    const contents = scenarios.admin.projects[0].vectorContents;
    contents.push(
      {
        components: [],
        config: { features: { object: { first: 1, second: 2 } } },
        ref: "registry//value-test:left",
      },
      {
        components: [],
        config: {
          features: {
            object: Object.fromEntries([
              ["second", 2],
              ["first", 1],
            ]),
            toString: false,
          },
        },
        ref: "registry//value-test:right",
      },
    );
    try {
      const { data } = await client.request("get", "/v1/projects/{projectId}/vectors/diff", {
        params: {
          path: { projectId: "payments-platform" },
          query: { left: "registry//value-test:left", right: "registry//value-test:right" },
        },
      });
      expect(data?.config?.features).toEqual([
        { changeType: "added", key: "toString", rightValue: false },
      ]);
    } finally {
      contents.splice(-2);
    }
  });
});
