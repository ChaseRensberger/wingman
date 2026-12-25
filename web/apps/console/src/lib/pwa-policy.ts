export function restorableRoute(value: string, origin: string): string | undefined {
  try {
    const url = new URL(value, origin);
    if (url.origin !== origin || url.username || url.password) return;
    if (!/^\/console\/(?:sessions(?:\/[^/]+)?)?$/.test(url.pathname)) return;
    const project = url.searchParams.get("project");
    return url.pathname + (project ? `?${new URLSearchParams({ project })}` : "");
  } catch {
    return;
  }
}
