// state.js owns the page bootstrap and persisted UI state.
	// readState reads the bootstrap JSON embedded in the page.
	function readState() {
		try {
			return JSON.parse(document.getElementById("next-index-bootstrap").textContent);
		} catch (error) {
			return null;
		}
	}

var THEME_KEY = "next-index-theme";
var SORT_KEY = "next-index-sort";

	// storageGet reads a localStorage value without throwing.
	function storageGet(key) {
		try {
			return localStorage.getItem(key);
		} catch (error) {
			return null;
		}
	}

	// storageSet writes or, for null, removes a localStorage value.
	function storageSet(key, value) {
		try {
			if (value === null) {
				localStorage.removeItem(key);
			} else {
				localStorage.setItem(key, value);
			}
		} catch (error) {
			/* ignore */
		}
	}

	// themeValue returns a valid theme name or an empty string.
	function themeValue(value) {
		return value === "light" || value === "dark" ? value : "";
	}

var state = readState();
var parameters = new URLSearchParams(window.location.search);

if (state) {
	state.entries = Array.isArray(state.entries) ? state.entries : [];
	state.crumbs = Array.isArray(state.crumbs) ? state.crumbs : [];
	state.theme = themeValue(parameters.get("theme")) || themeValue(storageGet(THEME_KEY));
	state.sort = readSort();
	state.uploads = [];
	state.uploading = false;
	state.selection = {};
	state.selecting = false;
}

	// readSort reads the saved sort key and direction from localStorage.
	function readSort() {
		try {
			var parsed = JSON.parse(storageGet(SORT_KEY));

			if (parsed && ["name", "size", "mod"].indexOf(parsed.key) !== -1 && (parsed.dir === 1 || parsed.dir === -1)) {
				return parsed;
			}
		} catch (error) {
			/* ignore */
		}

		return { key: "name", dir: 1 };
	}

	// selected returns the names of selected entries.
	function selected() {
		return Object.keys(state.selection);
	}

	// findEntry finds an entry by name in the current listing.
	function findEntry(name) {
		return state.entries.find(function (entry) {
			return entry.name === name;
		});
	}

	// parentEntry returns the parent entry unless this is the root folder.
	function parentEntry() {
		return state.parent && state.parent.name !== "/" ? state.parent : null;
	}

export { state, THEME_KEY, SORT_KEY, storageSet, themeValue, selected, findEntry, parentEntry };
