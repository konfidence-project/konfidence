import { lingui } from "@lingui/vite-plugin";
import tailwindcss from "@tailwindcss/vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import babel from "@rolldown/plugin-babel";
import react, { reactCompilerPreset } from "@vitejs/plugin-react";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { dirname, join } from "node:path";
import { defineConfig, type Plugin } from "vitest/config";

const require = createRequire(import.meta.url);

// Web 5a: the build ships the licence text of each font under /licenses/.
function licenses(): Plugin {
  const fonts = {
    "inter.txt": "@fontsource-variable/inter",
    "roboto-mono.txt": "@fontsource-variable/roboto-mono",
  };
  return {
    name: "font-licenses",
    generateBundle() {
      for (const [file, pkg] of Object.entries(fonts)) {
        const dir = dirname(require.resolve(`${pkg}/package.json`));
        this.emitFile({
          type: "asset",
          fileName: `licenses/${file}`,
          source: readFileSync(join(dir, "LICENSE"), "utf8"),
        });
      }
    },
  };
}

export default defineConfig({
  plugins: [
    // The router plugin runs first, so it writes routeTree.gen.ts before React reads the routes.
    tanstackRouter({
      target: "react",
      routesDirectory: "./src/routes",
      generatedRouteTree: "./src/routeTree.gen.ts",
    }),
    // Lingui runs before the compiler, because it expands the macros.
    lingui({ macroTransform: true }),
    react(),
    babel({ presets: [reactCompilerPreset()] }),
    tailwindcss(),
    licenses(),
  ],
  test: {
    environment: "jsdom",
    // Playwright runs the e2e flows, Vitest must not pick them up.
    exclude: ["e2e/**", "node_modules/**"],
  },
});
