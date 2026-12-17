import { lingui } from "@lingui/vite-plugin";
import tailwindcss from "@tailwindcss/vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

export default defineConfig({
  plugins: [
    // The router plugin runs first, so it writes routeTree.gen.ts before React reads the routes.
    tanstackRouter({
      target: "react",
      routesDirectory: "./src/routes",
      generatedRouteTree: "./src/routeTree.gen.ts",
    }),
    react(),
    lingui({ macroTransform: true }),
    tailwindcss(),
  ],
  test: {
    environment: "jsdom",
    // Playwright runs the e2e flows, Vitest must not pick them up.
    exclude: ["e2e/**", "node_modules/**"],
  },
});
