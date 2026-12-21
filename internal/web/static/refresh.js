const refreshMeta = document.querySelector('meta[http-equiv="refresh"]');
const refreshInterval = Number(refreshMeta.content) * 1_000;
const loadedAt = Date.now();

document.addEventListener("visibilitychange", () => {
  if (!document.hidden && Date.now() - loadedAt >= refreshInterval) {
    window.location.reload();
  }
});
