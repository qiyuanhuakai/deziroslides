// Inputs have already passed release.mjs and the public-key verifier. Each
// channel owns exactly four paths on the same compare-and-swap protected ref.
const targets = [
  "linux-amd64",
  "linux-arm64",
  "windows-amd64",
  "windows-arm64",
];

function versionParts(value) {
  const fields =
    /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-rc\.([1-9]\d{0,3}))?$/.exec(
      value,
    );
  if (!fields) throw Error("invalid update version: " + value);
  return [...fields.slice(1, 4), fields[4] ?? "10000"].map(BigInt);
}

export function planFeed(tag, published, previous) {
  if (!tag?.startsWith("v")) throw Error("expected a release tag");
  const version = tag.slice(1);
  const next = versionParts(version);
  const prefix = version.includes("-rc.") ? "preview/" : "";
  const before = new Set();
  let identical = true;
  const additions = targets.map((target) => {
    const file = "update-" + target + ".json";
    const path = prefix + file;
    const data = published(file);
    const manifest = JSON.parse(data);
    if (
      manifest.target !== target ||
      manifest.version !== version ||
      !manifest.proof ||
      !manifest.signature ||
      !manifest.signature2
    )
      throw Error("manifest does not match signed release: " + file);
    const old = previous(path);
    if (old) {
      const prior = JSON.parse(old);
      if (
        prior.target !== target ||
        prior.version.includes("-rc.") !== Boolean(prefix)
      )
        throw Error("inconsistent mirror: " + path);
      before.add(prior.version);
    } else {
      before.add(null);
    }
    identical &&= data.equals(old ?? Buffer.alloc(0));
    return { path, contents: data.toString("base64") };
  });
  if (before.size !== 1)
    throw Error("inconsistent platform versions on update mirror");
  const [current] = before;
  if (current !== null) {
    const prev = versionParts(current);
    const index = next.findIndex((n, i) => n !== prev[i]);
    if (index === -1) {
      if (!identical) throw Error("refusing to replace an existing release");
      return { status: "current", additions: [] };
    }
    if (prev[index] > next[index]) return { status: "older", additions: [] };
  }
  return { status: "publish", additions };
}
