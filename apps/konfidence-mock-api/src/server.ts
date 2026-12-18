import cookie from "@fastify/cookie";
import swagger from "@fastify/swagger";
import swaggerUI from "@fastify/swagger-ui";
import fastify, { type FastifyError, type FastifyInstance, type FastifyRequest } from "fastify";
import openapiGlue from "fastify-openapi-glue";
import { dirname } from "node:path";
import { fileURLToPath } from "node:url";
import { delay, operationHandlers, securityHandlers, UI_ORIGINS } from "./handlers.js";

const OPENAPI_PATH = fileURLToPath(new URL("../../../api/openapi.yaml", import.meta.url));

// Swagger UI cannot start a session on its own, so point it at the mock login redirect.
const DOCS_BANNER = `document.addEventListener("DOMContentLoaded", () => {
  document.body.insertAdjacentHTML(
    "afterbegin",
    '<p style="font-family:sans-serif;padding:1rem"><a href="/docs/login">Start a mock session</a> before running authenticated requests.</p>',
  );
});
`;

const HTTP_NO_CONTENT = 204;

interface QuerystringSchema {
  properties?: Record<string, { type?: unknown }>;
}

// The query parser yields a plain string for a parameter sent once; exploded OpenAPI arrays
// (e.g. `refs`) accept that form, but type coercion stays off for every other value.
const wrapSingleArrayQueryValues = async (request: FastifyRequest): Promise<void> => {
  const schema = request.routeOptions.schema?.querystring as QuerystringSchema | undefined;
  const query = request.query as Record<string, unknown>;
  for (const [name, property] of Object.entries(schema?.properties ?? {})) {
    if (property.type === "array" && typeof query[name] === "string") {
      query[name] = [query[name]];
    }
  }
};

const createMockServer = async (): Promise<FastifyInstance> => {
  const server = fastify({
    ajv: { customOptions: { coerceTypes: false, validateFormats: false } },
  });

  server.addHook("onRequest", delay);
  server.addHook("onRequest", async (request, reply) => {
    const { origin } = request.headers;
    if (!origin || !UI_ORIGINS.has(origin)) {
      return;
    }

    reply.headers({
      "access-control-allow-credentials": "true",
      "access-control-allow-headers": "Authorization, Content-Type",
      "access-control-allow-methods": "GET, HEAD, POST, PUT, PATCH, DELETE, OPTIONS",
      "access-control-allow-origin": origin,
      vary: "Origin",
    });
    if (request.method === "OPTIONS") {
      return reply.code(HTTP_NO_CONTENT).send();
    }
  });

  server.addHook("preValidation", wrapSingleArrayQueryValues);

  server.setErrorHandler((error: FastifyError, _request, reply) => {
    const status = error.statusCode ?? 500;
    const message = error.name === "Unauthorized" ? "Authentication required" : error.message;
    return reply.code(status).send({ error: { code: String(status), message } });
  });

  server.setNotFoundHandler((_request, reply) =>
    reply.code(404).send({ error: { code: "404", message: "Not found" } }),
  );

  await server.register(cookie);
  await server.register(swagger, {
    mode: "static",
    specification: { baseDir: dirname(OPENAPI_PATH), path: OPENAPI_PATH },
  });

  server.get("/docs/login", (_request, reply) => {
    const returnUrl = "/docs/";
    return reply.redirect(`/api/v1/login?return_url=${encodeURIComponent(returnUrl)}`);
  });

  await server.register(swaggerUI, {
    routePrefix: "/docs",
    theme: {
      js: [{ content: DOCS_BANNER, filename: "mock-api.js" }],
      title: "Konfidence Mock API",
    },
    uiConfig: { withCredentials: true },
  });

  await server.register(openapiGlue, {
    prefix: "/api",
    securityHandlers,
    serviceHandlers: operationHandlers,
    specification: OPENAPI_PATH,
  });
  await server.ready();

  return server;
};

export { createMockServer };
