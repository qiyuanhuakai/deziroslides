// Only the opt-in HTML verification target starts an external browser.
// No editor, presentation window, credentials or IPC bindings are exposed.
import { previewFrame } from "./overlay/preview";
import { headless } from "./overlay/static";

import { boot } from "./bootstrap";
const ready = boot();
Object.assign(window, {
  dzsHeadless: async (...args: Parameters<typeof headless>) => {
    await ready;
    return headless(...args);
  },
  dzsPreview: async (...args: Parameters<typeof previewFrame>) => {
    await ready;
    return previewFrame(...args);
  },
});
