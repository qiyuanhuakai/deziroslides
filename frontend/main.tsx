import { createRoot } from "react-dom/client";
import { Editor } from "./editor/editor";
import { preview } from "./overlay/preview";
import { native } from "./overlay/native";
const mode = new URLSearchParams(location.search).get("mode");
if (mode === "preview")
  preview(new URLSearchParams(location.search).get("id")!);
else if (mode === "audience" || mode === "speaker") native(mode === "speaker");
else createRoot(document.getElementById("app")!).render(<Editor />);
