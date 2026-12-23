// Generate exact NSIS install and removal lists. Never recursively delete a
// directory that might also contain files added by the user.
import { readFileSync, writeFileSync } from "node:fs";
import { win32 } from "node:path";

const files = readFileSync("packaging/skill-files.txt", "utf8")
  .trim()
  .split(/\s+/);
const install = ["!macro InstallSkill"];
const remove = ["!macro RemoveSkill base"];
const dirs = new Set();
for (const file of files) {
  if (!/^[\w./-]+$/.test(file) || file.includes("..")) throw Error(file);
  const dest = win32.join("bin", "resources", file);
  const parent = win32.dirname(dest);
  install.push(
    '  SetOutPath "$INSTDIR\\' + parent + '"',
    '  File "' + file + '"',
  );
  remove.push('  Delete "${base}\\' + dest + '"');
  for (let dir = parent; dir !== "bin"; dir = win32.dirname(dir)) dirs.add(dir);
}
for (const dir of [...dirs].sort((a, b) => b.length - a.length))
  remove.push('  RMDir "${base}\\' + dir + '"');
writeFileSync(
  "build/skill.nsh",
  [...install, "!macroend", ...remove, "!macroend", ""].join("\n"),
);
