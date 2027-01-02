import type { TestInfo } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { existsSync } from "node:fs";
import { resolve } from "node:path";

// Leave the actual user profile untouched, even for local Playwright runs.
export function lessonEnv(cli: string, info: TestInfo, name: string) {
  const root = resolve("../examples/extensions");
  const slug = [
    "mathematics",
    "academic",
    "motion",
    "physics",
    "data-visualization",
    "computer-science",
  ].find((p) => existsSync(resolve(root, p, "examples", name + ".json")));
  if (!slug) throw new Error("No fixture for " + name);
  const env = { ...process.env, DZS_PACKAGE_DIR: info.outputPath("library") };
  const out = info.outputPath(name + ".dzsp");
  if (!existsSync(out)) {
    for (const args of [
      ["pack", resolve(root, slug), "--out", out],
      ["install", out],
    ]) {
      execFileSync(cli, ["package", ...args], { windowsHide: true, env });
    }
  }
  return env;
}
