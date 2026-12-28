const main = document.querySelector("main");
const base = location.pathname.startsWith("/console/") ? "/console/" : "/app/";
if (matchMedia("(display-mode: standalone)").matches || navigator.standalone) {
  try {
    if (location.pathname === base && !location.search && !location.hash) {
      const url = new URL(localStorage.getItem("wingman-pwa-route") || base, location.origin);
      if (url.origin === location.origin && /^\/(app|console)\/sessions\/[^/]+$/.test(url.pathname)) {
        history.replaceState(null, "", base + "sessions/" + url.pathname.split("/").pop() + url.search);
      }
    }
    addEventListener("visibilitychange", () => {
      if (document.hidden && (location.pathname === base || location.pathname.startsWith(base + "sessions/"))) {
        localStorage.setItem("wingman-pwa-route", location.pathname + location.search);
      }
    });
  } catch (error) {
    console.warn(error);
  }
}
try {
  const { default: init } = await import("./app.js");
  await init();
  main.remove();
  if ("serviceWorker" in navigator) {
    navigator.serviceWorker.register(base + "sw.js", { scope: base, updateViaCache: "none" }).catch(console.warn);
  }
} catch (error) {
  console.error(error);
  main.querySelector("span").textContent = "Wingman could not start.";
  const retry = document.createElement("a");
  retry.href = location.href;
  retry.textContent = "Reload";
  main.append(retry);
}
