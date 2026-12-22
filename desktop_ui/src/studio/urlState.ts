import type { StudioView } from "./types";

export const STUDIO_VIEWS: StudioView[] = [
  "chat",
  "canvas",
  "evidence",
  "review",
  "publish",
  "standards",
  "attachments",
  "settings",
  "admin",
  "about",
];

const LAST_PROJECT_KEY = "thesisloom:last-project";

export function readProjectFromUrl(): string {
  if (typeof window === "undefined") return "";
  return new URLSearchParams(window.location.search).get("project")?.trim() || "";
}

export function readViewFromUrl(): StudioView {
  if (typeof window === "undefined") return "chat";
  const raw = new URLSearchParams(window.location.search).get("view") || "";
  return (STUDIO_VIEWS as string[]).includes(raw) ? (raw as StudioView) : "chat";
}

export function readLastProject(): string {
  if (typeof window === "undefined") return "";
  try {
    return localStorage.getItem(LAST_PROJECT_KEY)?.trim() || "";
  } catch {
    return "";
  }
}

export function writeUrlState(project: string, view: StudioView) {
  if (typeof window === "undefined") return;
  const url = new URL(window.location.href);
  if (project) url.searchParams.set("project", project);
  else url.searchParams.delete("project");
  if (view && view !== "chat") url.searchParams.set("view", view);
  else url.searchParams.delete("view");
  window.history.replaceState(null, "", `${url.pathname}${url.search}${url.hash}`);
  if (project) {
    try {
      localStorage.setItem(LAST_PROJECT_KEY, project);
    } catch {
      /* ignore */
    }
  }
}
