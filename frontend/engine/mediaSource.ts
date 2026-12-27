import type { Obj } from "./plan";

// Local editor handles have a fixed, opaque shape. Untrusted document fields
// can never turn this into a remote URL. Standalone players retain inline data.
export function mediaURL(asset: Obj) {
  if (
    typeof asset.relative === "string" &&
    /^media\/[a-f0-9]{64}\.(?:png|jpg|webp|mp4)$/.test(asset.relative)
  )
    return asset.relative;
  if (
    typeof asset.localURL === "string" &&
    /^\/__dzs\/[a-f0-9-]{36}$/.test(asset.localURL)
  )
    return asset.localURL;
  return "data:" + asset.mediaType + ";base64," + asset.data;
}

export function clipTime(photo: HTMLElement, elapsed: number, total: number) {
  const until = Number(photo.dataset.clipEnd) || total;
  const end = Math.min(total, until);
  const begin = Math.min(
    Number(photo.dataset.clipStart) || 0,
    Math.max(0, end - 0.001),
  );
  const span = end - begin;
  const t = Math.max(0, elapsed);
  const loop = photo.dataset.clipLoop === "true" && span > 0;
  return {
    time: loop
      ? begin + (t % span)
      : Math.min(begin + t, Math.max(begin, end - 0.001)),
    ended: !loop && t >= span,
  };
}
