// Node refuses a `.tsx` import (`ERR_UNKNOWN_FILE_EXTENSION`). A behaviour test that renders a
// component needs the real module, not its source text, so this loader transpiles `.tsx` with the
// already installed Vite/oxc transform. It is a test helper, not a product module.
import { readFile } from "node:fs/promises";
import { transformWithOxc } from "vite";

export async function load(url, context, nextLoad) {
  if (url.endsWith(".tsx")) {
    const source = await readFile(new URL(url), "utf8");
    const out = await transformWithOxc(source, new URL(url).pathname);
    return { format: "module", source: out.code, shortCircuit: true };
  }
  return nextLoad(url, context);
}
