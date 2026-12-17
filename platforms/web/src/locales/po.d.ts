// @lingui/vite-plugin compiles a .po file into the messages of its catalogue on import.
declare module "*.po" {
  import type { Messages } from "@lingui/core";
  export const messages: Messages;
}
