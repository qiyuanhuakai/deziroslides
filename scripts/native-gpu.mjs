// Build against a private, pinned MyGo tree. The normal Go module cache,
// user preferences, source go.mod and go.sum are never modified here.
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import {
  chmodSync,
  cpSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  renameSync,
  writeFileSync,
} from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const upstream = "github.com/egoist/mygo";
const read = (f) => readFileSync(f, "utf8").replaceAll("\r\n", "\n");
const components = {
  "internal/graphics/policy.go": "internal/graphics/policy.go",
  "internal/graphics/frame.go": "internal/graphics/frame.go",
  "internal/gpu/d3d11/device/preference_windows.go":
    "scripts/mygo/adapter_windows.go.in",
  "internal/gpu/d3d11/report_windows.go": "scripts/mygo/report_windows.go.in",
  "internal/gpu/d3d11/instances_windows.go":
    "scripts/mygo/instances_windows.go.in",
  "internal/gpu/vulkan/preference_linux.go": "scripts/mygo/adapter_linux.go.in",
  "internal/gpu/vulkan/report_linux.go": "scripts/mygo/report_linux.go.in",
  "ui/graphics.go": "scripts/mygo/ui_graphics.go.in",
};

function extend(root) {
  const files = [];
  function write(f, source) {
    const path = join(root, f);
    // Linux module directories can be read-only too. Enable writes only
    // on directories in this fresh private copy.
    let parent = root;
    for (const part of dirname(f).split("/")) {
      chmodSync(parent, 0o755);
      parent = join(parent, part);
      mkdirSync(parent, { recursive: true });
    }
    chmodSync(parent, 0o755);
    // cpSync copies read-only module source (never hard links).
    if (existsSync(path)) chmodSync(path, 0o644);
    writeFileSync(path, source);
    files.push(path);
  }
  for (const [file, source] of Object.entries(components))
    write(file, read(source));
  function edit(file, ...pairs) {
    let s = read(join(root, file));
    for (const [from, to] of pairs) {
      if (s.split(from).length !== 2)
        throw Error("Check pinned MyGo extension in " + file + " near " + from);
      s = s.replace(from, () => to);
    }
    write(file, s);
  }
  const observer = [
    ["import (", 'import (\n "github.com/egoist/mygo/internal/graphics"'],
    [
      "type Renderer struct {",
      "type Renderer struct {\n observation *graphics.Frame",
    ],
  ];
  edit("internal/gpu/d3d11/device/device.go", [
    "if driver == hardware {",
    "if driver == hardware {\n if flags==0&&preferredAdapter(try){return device,context,false,nil}",
  ]);
  edit(
    "internal/gpu/vulkan/shared.go",
    [
      "type device struct {",
      "type device struct {\n compatibleAlternates []*candidate",
    ],
    [
      'return pickDevice(cands, os.Getenv("MYGO_GPU_DEVICE"), software)',
      'return d.preferredVulkan(cands, os.Getenv("MYGO_GPU_DEVICE"), software)',
    ],
    [
      "d.destroy()\n\t\treturn nil, err\n\t}\n\treturn d, nil",
      "d.destroy()\n return tryAlternates(d.compatibleAlternates,err)\n }\n d.compatibleAlternates=nil\n return d,nil",
    ],
  );
  edit(
    "ui/path_spill.go",
    [
      "type pathSpill struct {",
      "type pathSpill struct {\n watch *GraphicsFrame",
    ],
    [
      "l.reset(s)",
      "l.reset(s)\n l.watch=nil\n if h,ok:=e.host.(*windowHost);ok{l.watch=h.observation}",
    ],
    ["l.draw.Over(&l.dst, &l.mini, l.pend)", "l.measureFlush()"],
    ["l.flush()\n\t\t\tl.show()", "l.flush()\n l.watch=nil\n l.show()"],
  );
  edit("ui/paint.go", ["e.finishSpills()", "e.measuredFinishSpills()"]);
  edit(
    "ui/window.go",
    [
      "type windowHost struct {",
      "type windowHost struct {\n observation *GraphicsFrame\n spillsAtStart uint64",
    ],
    [
      "h.lastPresent = time.Now()\n\th.armIdle(frameIdle)",
      "h.lastPresent = time.Now()\n if h.observation!=nil{defer h.observeSubmit(h.lastPresent)}\n h.armIdle(frameIdle)",
    ],
    [
      "err := g.Render(s)",
      "if h.observation!=nil{if r,ok:=g.(graphicsObserver);ok{r.ObserveUploads(h.observation)}}\n err := g.Render(s)",
    ],
    [
      "if retry {\n\t\t\t// Where the first frame had one, the GPU may come back.\n\t\t\th.retryLater()\n\t\t}",
      "h.retryLater()",
    ],
    [
      "case r == nil:\n\t\treturn\n\tcase !retry:\n\t\th.onGPU = !software(r)\n\tcase h.onGPU && software(r):",
      "case r==nil:\n if n.DMABUF!=nil{h.retryLater()}; return\n case !retry && !software(r):\n h.onGPU=true\n case software(r):",
    ],
  );
  edit("internal/gpu/vulkan/vulkan.go", ...observer);
  edit("internal/gpu/vulkan/mem.go", [
    "r.barrier(im, layoutTransferDst)\n\tfor _, rc := range rects {",
    "if r.observation!=nil{defer r.uploadStart(rects,bpp)()}\n r.barrier(im, layoutTransferDst)\n for _, rc := range rects {",
  ]);
  const update = (region, data, pitch, bytes) => {
    const stmt =
      "call(r.ctx, ctxUpdateSubresource, t.tex, 0, " +
      region +
      ", uintptr(unsafe.Pointer(&" +
      data +
      "[0])), uintptr(" +
      pitch +
      "), 0)";
    return [
      stmt,
      "var uploadStart time.Time\n if r.observation!=nil{uploadStart=time.Now()}\n " +
        stmt +
        "\n if r.observation!=nil{r.uploadComplete(uploadStart," +
        bytes +
        ")}",
    ];
  };
  edit("internal/gpu/d3d11/shared.go", [
    "r.useDevice(&sharedDevice{})\n\tr.dev, r.classes",
    "d.trimOnWindowRelease()\n r.useDevice(&sharedDevice{})\n r.dev, r.classes",
  ]);
  edit(
    "internal/gpu/d3d11/d3d11.go",
    ...observer,
    [
      "hwnd uintptr\n",
      "hwnd uintptr\n route displayRoute\n instances instanceBins\n",
    ],
    // Retire dead masks sooner in dense frames. Keep the normal 240-frame
    // lifetime for reusable images and the default cadence for small windows.
    [
      "if r.frame-r.swept >= sweepEvery {",
      "if age:=r.frame-r.swept; age>=sweepEvery || age>=12 && len(r.images)+len(r.canvases)>=64 {",
    ],
    ["if n > r.instCap {", "r.selectInstanceBuffer(n)\n if n > r.instCap {"],
    ["max(n*3/2, 1024)", "max(n*3/2, 8)"],
    [
      "for _, p := range []*uintptr{&r.visual,",
      "r.releaseSpareInstances()\n for _, p := range []*uintptr{&r.visual,",
    ],
    [
      "free(&r.instBuf)\n\tr.instCap = 0",
      "r.releaseSpareInstances()\n free(&r.instBuf)\n r.instCap = 0",
    ],
    [
      "hr := presentCall(r.swapChain, sync, flags, params)",
      "var beforePresent time.Time\n if r.observation!=nil{beforePresent=time.Now()}\n hr := presentCall(r.swapChain, sync, flags, params)",
    ],
    [
      "if uint32(hr) == dxgiErrorWasStillDrawing {\n\t\treturn errStillDrawing",
      "if q:=r.observation;q!=nil{q.PresentCalled=true;q.PresentUS+=time.Since(beforePresent).Microseconds()}\n if uint32(hr) == dxgiErrorWasStillDrawing {\n return errStillDrawing",
    ],
    [
      "init = &subresourceData{SysMem:",
      "if r.observation!=nil{defer r.uploadComplete(time.Now(),w*h*bpp)}\n init = &subresourceData{SysMem:",
    ],
    update("0", "a.Pix", "a.W*a.BPP", "a.W*a.H*a.BPP"),
    update(
      "uintptr(unsafe.Pointer(&b))",
      "src",
      "a.W*a.BPP",
      "rc.Dx()*rc.Dy()*a.BPP",
    ),
    update("0", "pix", "w*4", "w*h*4"),
  );
  execFileSync("gofmt", ["-w", ...files], { stdio: "inherit" });
}

export function prepareGraphics() {
  const source = JSON.parse(
    execFileSync("go", ["mod", "download", "-json", upstream], {
      encoding: "utf8",
    }),
  );
  if (
    source.Replace ||
    !source.Dir ||
    !source.Sum ||
    source.Version !== "v1.0.0-beta.16" ||
    !read("go.sum")
      .split("\n")
      .includes(`${upstream} ${source.Version} ${source.Sum}`)
  )
    throw Error(
      "Fetch the pinned MyGo module with go mod download before building",
    );
  const fingerprint = createHash("sha256").update(source.Sum);
  for (const path of [
    fileURLToPath(import.meta.url),
    "go.mod",
    "go.sum",
    ...Object.values(components),
  ])
    fingerprint.update(read(path));
  const base = ".tmp/native-graphics",
    target = base + "/" + fingerprint.digest("hex").slice(0, 20);
  mkdirSync(base, { recursive: true });
  if (!existsSync(target)) {
    const tmp = mkdtempSync(base + "/work-"),
      root = join(tmp, "mygo");
    cpSync(source.Dir, root, { recursive: true });
    extend(root);
    writeFileSync(
      join(tmp, "native.mod"),
      read("go.mod") + "\nreplace " + upstream + " => ./" + target + "/mygo\n",
    );
    writeFileSync(join(tmp, "native.sum"), read("go.sum"));
    // A scanner may briefly hold a freshly written file on Windows.
    // Publish only the complete directory. Another build may win the race.
    for (let retry = 0; ; retry++) {
      try {
        renameSync(tmp, target);
        break;
      } catch (err) {
        if (existsSync(target)) break;
        if (
          process.platform !== "win32" ||
          !["EACCES", "EPERM", "EBUSY"].includes(err.code) ||
          retry >= 6
        )
          throw err;
        Atomics.wait(
          new Int32Array(new SharedArrayBuffer(4)),
          0,
          0,
          25 << retry,
        );
      }
    }
  }
  return target + "/native.mod";
}
if (
  process.argv[1] &&
  resolve(process.argv[1]) === fileURLToPath(import.meta.url)
)
  console.log(prepareGraphics());
