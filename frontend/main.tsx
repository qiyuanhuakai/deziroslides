import { createRoot } from "react-dom/client";
import { Editor } from "./editor/editor";
import { suggest } from "./editor/layout";
import { preview, previewFrame } from "./overlay/preview";
import { native } from "./overlay/native";
import { staticRender, headless } from "./overlay/static";
const mode = new URLSearchParams(location.search).get("mode");
if (mode === "headless")
  Object.assign(window, {
    dzsHeadless: headless,
    dzsPreview: previewFrame,
    dzsLayout: suggest,
  });
else if (mode === "static")
  staticRender(new URLSearchParams(location.search).get("id")!);
else if (mode === "preview")
  preview(new URLSearchParams(location.search).get("id")!);
else if (mode === "audience" || mode === "speaker") native(mode === "speaker");
else createRoot(document.getElementById("app")!).render(<Editor />);
