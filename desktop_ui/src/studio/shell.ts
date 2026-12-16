interface WebViewBridge {
  postMessage: (message: unknown) => void;
  addEventListener: (type: "message", listener: (event: { data: unknown }) => void) => void;
}

interface ChromeLike {
  webview?: WebViewBridge;
}

declare global {
  interface Window {
    __THESISLOOM_SHELL__?: { platform?: string };
    chrome?: ChromeLike;
  }
}

export function inShell(): boolean {
  return typeof window !== "undefined" && Boolean(window.__THESISLOOM_SHELL__);
}

function bridge(): WebViewBridge | undefined {
  return window.chrome?.webview;
}

export function shellAction(action: "drag" | "minimize" | "maximize" | "close" | "fullscreen"): void {
  bridge()?.postMessage(action);
}

export function notifyShellTheme(theme: "mono-dark" | "mono-light"): void {
  bridge()?.postMessage(theme === "mono-light" ? "theme:light" : "theme:dark");
}

export function installShellHotkeys(): () => void {
  if (!inShell()) return () => {};
  const handler = (event: KeyboardEvent) => {
    if (event.key !== "F11") return;
    event.preventDefault();
    shellAction("fullscreen");
  };
  window.addEventListener("keydown", handler, true);
  return () => window.removeEventListener("keydown", handler, true);
}

export function onShellState(listener: (maximized: boolean) => void): () => void {
  const ch = bridge();
  if (!ch) return () => {};
  const handler = (event: { data: unknown }) => {
    const data = event.data;
    if (data && typeof data === "object" && "maximized" in data) {
      listener(Boolean((data as { maximized: unknown }).maximized));
    }
  };
  ch.addEventListener("message", handler);
  return () => {};
}
