export function localFields(raw: string, now = new Date()): string {
  const pad = (n: number) => String(n).padStart(2, "0");
  const day =
    now.getFullYear() +
    "-" +
    pad(now.getMonth() + 1) +
    "-" +
    pad(now.getDate());
  const time = pad(now.getHours()) + ":" + pad(now.getMinutes());
  return raw.replace(/\{(date|time|time:seconds|datetime)\}/g, (_, k) =>
    k === "date"
      ? day
      : k === "time"
        ? time
        : k === "time:seconds"
          ? time + ":" + pad(now.getSeconds())
          : day + " " + time,
  );
}
