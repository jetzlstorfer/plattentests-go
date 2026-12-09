export function initializeTheme() {
  const system = matchMedia("(prefers-color-scheme: dark)");
  const key = "plattentests-color-mode";
  const valid = (value) => value === "light" || value === "dark";
  let preference = new URL(location.href).searchParams.get("mode");
  if (!valid(preference)) {
    try {
      preference = localStorage.getItem(key);
    } catch (error) {
      console.warn("Could not read the saved color mode; using system appearance.", error);
    }
  }
  const apply = () => {
    const mode = valid(preference) ? preference : system.matches ? "dark" : "light";
    document.documentElement.dataset.mode = mode;
    document.querySelector('meta[name="theme-color"]').content = mode === "dark" ? "#20231f" : "#f3f4ef";
    for (const button of document.querySelectorAll("[data-color-mode]")) {
      button.setAttribute("aria-pressed", String(button.dataset.colorMode === mode));
    }
  };
  for (const button of document.querySelectorAll("[data-color-mode]")) {
    button.addEventListener("click", () => {
      preference = button.dataset.colorMode;
      const url = new URL(location.href);
      url.searchParams.set("mode", preference);
      history.replaceState(null, "", url);
      try {
        localStorage.setItem(key, preference);
      } catch (error) {
        console.warn("Could not persist color mode; it remains in this page URL.", error);
      }
      apply();
    });
  }
  system.addEventListener("change", apply);
  apply();
}
