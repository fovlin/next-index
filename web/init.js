(function () {
	var theme = "";

	try {
		theme = localStorage.getItem("next-index-theme") || "";
	} catch (error) {
		/* ignore */
	}

	var query = new URLSearchParams(window.location.search).get("theme");
	if (query === "light" || query === "dark") {
		theme = query;
	} else if (theme !== "light" && theme !== "dark") {
		theme = "";
	}

	if (theme) {
		document.documentElement.dataset.theme = theme;
	}
})();
