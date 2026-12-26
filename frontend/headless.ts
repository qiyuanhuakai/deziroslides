// Only the opt-in HTML verification target starts an external browser.
// No editor, presentation window, credentials or IPC bindings are exposed.
import { previewFrame } from "./overlay/preview";
import { headless } from "./overlay/static";

Object.assign(window, { dzsHeadless: headless, dzsPreview: previewFrame });
