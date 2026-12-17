import babelParser from "@babel/eslint-parser";
import reactHooks from "eslint-plugin-react-hooks";

export default [
  {
    ignores: ["dist", "test-results", "playwright-report", "src/routeTree.gen.ts"],
  },
  {
    files: ["**/*.{ts,tsx}", "public/*.js"],
    plugins: { "react-hooks": reactHooks },
    languageOptions: {
      parser: babelParser,
      parserOptions: {
        requireConfigFile: false,
        // The Babel presets alone cannot read TypeScript, so the parser plugins carry it.
        babelOptions: {
          babelrc: false,
          configFile: false,
          parserOpts: { plugins: ["typescript", "jsx"] },
        },
      },
    },
    rules: reactHooks.configs.flat.recommended.rules,
  },
];
