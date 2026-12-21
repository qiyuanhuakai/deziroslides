// Run only after the public release has passed release.mjs verification.
// A compare-and-swap keeps a stale job from replacing a newer feed.
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { join } from "node:path";

const [, , directory, expectedHeadOid] = process.argv;
const { GITHUB_REPOSITORY: repo, GITHUB_REF_NAME: tag } = process.env;
if (
  !repo ||
  !/^v\d+\.\d+\.\d+$/.test(tag) ||
  !/^[0-9a-f]{40}$/.test(expectedHeadOid)
)
  throw Error("expected a release tag and updates branch head");

const additions = [
  "linux-amd64",
  "linux-arm64",
  "windows-amd64",
  "windows-arm64",
].map((target) => {
  const path = "update-" + target + ".json";
  const data = readFileSync(join(directory, path));
  const manifest = JSON.parse(data);
  if (manifest.target !== target || "v" + manifest.version !== tag)
    throw Error("manifest does not match release: " + path);
  return { path, contents: data.toString("base64") };
});
const input = {
  query: `mutation Mirror($input:CreateCommitOnBranchInput!) {
    createCommitOnBranch(input:$input) {
      commit { oid signature { isValid wasSignedByGitHub } }
    }
  }`,
  variables: {
    input: {
      branch: { repositoryNameWithOwner: repo, branchName: "updates" },
      expectedHeadOid,
      message: { headline: "Publish " + tag + " update manifests" },
      fileChanges: { additions },
    },
  },
};
const response = execFileSync("gh", ["api", "graphql", "--input", "-"], {
  input: JSON.stringify(input),
  encoding: "utf8",
});
const { oid, signature } =
  JSON.parse(response).data.createCommitOnBranch.commit;
if (!signature?.isValid || !signature.wasSignedByGitHub)
  throw Error("missing GitHub signature on feed commit");
console.log(oid);
