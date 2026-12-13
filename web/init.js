(function () {
	var stored = localStorage.getItem("next-index-theme");
	var systemDark = window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches;

	if (stored === "light" || stored === "dark") {
		if (stored !== (systemDark ? "dark" : "light")) {
			document.documentElement.dataset.theme = stored;
		}
	}
})();
