// Run only after the public release has passed release.mjs verification.
// A compare-and-swap keeps a stale job from replacing a newer feed.
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { planFeed } from "./feed.mjs";

const [, , directory, expectedHeadOid] = process.argv;
const { GITHUB_REPOSITORY: repo, GITHUB_REF_NAME: tag } = process.env;
if (!repo || !/^[0-9a-f]{40}$/.test(expectedHeadOid))
  throw Error("expected repository and updates branch head");

const files = new Set(
  execFileSync("git", ["ls-tree", "-r", "--name-only", expectedHeadOid], {
    encoding: "utf8",
  }).split("\n"),
);
const { status, additions } = planFeed(
  tag,
  (file) => readFileSync(join(directory, file)),
  (path) =>
    files.has(path)
      ? execFileSync("git", ["show", expectedHeadOid + ":" + path])
      : null,
);
if (status !== "publish") {
  console.log(status);
  process.exit(0);
}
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
