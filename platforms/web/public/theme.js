// Runs before the first paint so the page never flashes the wrong theme.
// Keep the key in step with src/ui/theme.ts.
(function () {
  try {
    var stored = window.localStorage.getItem("konfidence.theme");
    if (stored === "light" || stored === "dark") {
      document.documentElement.setAttribute("data-theme", stored);
    }
  } catch (_) {
    // Blocked storage counts as System.
  }
})();
