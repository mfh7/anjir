// The page entry (spec R15). The scheme is resolved and put on the document here, before the first
// React render, so there is no flash of the wrong colourway: an explicit saved choice or the OS
// setting decides, and only the scheme is ever stored (view-state.ts owns the key and precedence).
// The brief flash of an unstyled document before this module runs is accepted by the spec.
import { createRoot } from "react-dom/client";
import { App } from "./App.tsx";
import { browserStorage, readSavedScheme, readView, resolveTheme } from "./view-state.ts";
import "./fonts.css";
import "./app.css";

// `readView` owns the whole precedence (a valid URL scheme, then the saved choice, then System), so the
// module applies the same decision App's first render starts from rather than a second copy of it.
const choice = readView(location.search, readSavedScheme(browserStorage())).scheme;
const prefersDark = typeof window.matchMedia === "function"
  ? window.matchMedia("(prefers-color-scheme: dark)").matches
  : false;
document.documentElement.dataset.theme = resolveTheme(choice, prefersDark);

createRoot(document.getElementById("root")!).render(<App />);
