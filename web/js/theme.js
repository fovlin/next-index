// theme.js controls theme selection and persistence.
import { state, THEME_KEY, storageSet, themeValue } from "./state.js";
import { icon } from "./icons.js";

	// systemTheme returns the OS color scheme preference.
	function systemTheme() {
		if (window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches) {
			return "dark";
		}

		return "light";
	}

	// currentTheme returns the active theme, stored or system.
	function currentTheme() {
		return state.theme || systemTheme();
	}

	// themeIcon returns the icon for the next theme toggle.
	function themeIcon() {
		return icon(currentTheme() === "dark" ? "sun" : "moon");
	}

	// updateThemeButton updates theme buttons without replacing the top bar.
	function updateThemeButton() {
		document.querySelectorAll("#theme-btn, #login-theme").forEach(function (button) {
			button.innerHTML = themeIcon();
		});
	}

	// syncTheme re-applies the theme and refreshes the theme button.
	function syncTheme() {
		applyTheme();
		updateThemeButton();
	}

	// applyTheme sets or clears data-theme on the root element.
	function applyTheme() {
		if (state.theme) {
			document.documentElement.dataset.theme = state.theme;
			return;
		}

		delete document.documentElement.dataset.theme;
	}

	// flipTheme toggles between light and dark, remembering the choice.
	function flipTheme() {
		var next = currentTheme() === "dark" ? "light" : "dark";

		if (next === systemTheme()) {
			state.theme = "";
			storageSet(THEME_KEY, null);
		} else {
			state.theme = next;
			storageSet(THEME_KEY, next);
		}

		applyTheme();
	}

	// toggleTheme toggles the theme and updates the theme button.
	function toggleTheme() {
		flipTheme();
		updateThemeButton();
	}

function initTheme() {
	applyTheme();

	if (window.matchMedia) {
		window.matchMedia("(prefers-color-scheme: dark)").addEventListener("change", function () {
			syncTheme();
		});
	}

	window.addEventListener("storage", function (event) {
		if (event.key !== null && event.key !== THEME_KEY) {
			return;
		}

		state.theme = themeValue(event.newValue);
		syncTheme();
	});
}

export { themeIcon, updateThemeButton, flipTheme, toggleTheme, initTheme };
