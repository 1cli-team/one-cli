import { runRelease } from "./release/cli.mts";
import { isMain, runMain } from "./lib/entrypoint.mts";

if (isMain(import.meta.url)) runMain(() => runRelease());
