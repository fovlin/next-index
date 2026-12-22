// app.js initialises the page, actions and event handlers.
import { state, selected, findEntry, parentEntry } from "./js/state.js";
import { startDownload } from "./js/ui.js";
import { initTheme, toggleTheme } from "./js/theme.js";
import { renderPage, toggleSelection, setSelected, toggleSelect, toggleSelectAll, toggleSort } from "./js/listing.js";
import { refresh } from "./js/api.js";
import { closeModal } from "./js/modal.js";
import { openLogin, confirmLogout, openMkdir, openRename, openTransfer, openDelete, openDetails, openMenu, openShellMenu, closeMenu, renderLoginPage, renderErrorPage, downloadEntry } from "./js/dialogs.js";
import { openUpload } from "./js/upload.js";
import { topbar, barRoot, listing, modalRoot } from "./js/dom.js";

// actions

var shellActions = {
	back: function () {
		var parent = parentEntry();
		window.location.href = parent ? parent.href : "/";
	},
	mkdir: function () {
		openMkdir();
	},
	upload: function () {
		openUpload();
	},
	login: function () {
		openLogin();
	},
	"download-folder": function () {
		startDownload(window.location.href);
	},
	"toggle-selection": toggleSelection,
	logout: confirmLogout,
	"batch-copy": function () {
		openTransfer("copy", selected());
	},
	"batch-move": function () {
		openTransfer("move", selected());
	},
	"batch-delete": function () {
		openDelete(selected());
	}
};

var entryActions = {
	details: function (entry) {
		openDetails(entry);
	},
	rename: function (entry) {
		openRename(entry);
	},
	delete: function (entry) {
		openDelete([entry.name]);
	},
	copy: function (entry) {
		openTransfer("copy", [entry.name]);
	},
	move: function (entry) {
		openTransfer("move", [entry.name]);
	},
	download: function (entry) {
		downloadEntry(entry);
	}
};

// handleAction dispatches toolbar and row actions by name.
function handleAction(action, name) {
	var run = shellActions[action];

	if (run) {
		run();
		return;
	}

	var entry = findEntry(name);

	if (!entry) {
		return;
	}

	run = entryActions[action];

	if (run) {
		run(entry);
	}
}

// events

// bindEvents registers delegated click and keyboard handlers.
function bindEvents() {
	topbar.addEventListener("click", function (event) {
		var button = event.target.closest("button");

		if (!button) {
			return;
		}

		if (button.id === "refresh-btn") {
			refresh();
		} else if (button.id === "theme-btn") {
			toggleTheme();
		} else if (button.id === "login-btn") {
			openLogin();
		} else if (button.id === "menu-btn") {
			event.stopPropagation();
			openShellMenu(button);
		}
	});

	barRoot.addEventListener("click", function (event) {
		var button = event.target.closest("[data-action]");

		if (button) {
			handleAction(button.dataset.action);
		}
	});

	listing.addEventListener("click", function (event) {
		var sortButton = event.target.closest("[data-sort]");

		if (sortButton) {
			toggleSort(sortButton.dataset.sort);
			return;
		}

		var checkbox = event.target.closest("[data-select]");

		if (checkbox) {
			event.stopPropagation();
			setSelected(checkbox.dataset.select, checkbox.checked);
			return;
		}

		if (event.target.closest("#select-all")) {
			toggleSelectAll();
			return;
		}

		if (state.selecting) {
			var target = event.target.closest(".row[data-name]");

			if (target) {
				event.preventDefault();

				if (findEntry(target.dataset.name)) {
					toggleSelect(target.dataset.name);
				}

				return;
			}
		}

		var menuButton = event.target.closest("[data-menu]");

		if (menuButton) {
			event.preventDefault();
			event.stopPropagation();
			openMenu(menuButton);
			return;
		}

		var action = event.target.closest("[data-action]");

		if (action) {
			event.preventDefault();
			event.stopPropagation();
			handleAction(action.dataset.action, action.dataset.name);
			return;
		}
	});

	document.addEventListener("keydown", function (event) {
		if (event.key === "Escape") {
			closeMenu(true);

			if (modalRoot.firstChild) {
				closeModal();
			}

			return;
		}

		if (event.ctrlKey || event.metaKey || event.altKey) {
			return;
		}

		var trigger = event.target.closest("#menu-btn, [data-menu]");

		if (trigger && (event.key === "ArrowDown" || event.key === "ArrowUp")) {
			event.preventDefault();

			if (trigger.id === "menu-btn") {
				openShellMenu(trigger, event.key === "ArrowUp");
			} else {
				openMenu(trigger, event.key === "ArrowUp");
			}

			return;
		}

		var target = event.target;
		var tag = (target.tagName || "").toLowerCase();

		if (tag === "input" || tag === "textarea" || tag === "select" || target.isContentEditable) {
			return;
		}

		if (modalRoot.firstChild || document.querySelector(".menu")) {
			return;
		}

		if (event.key === "u" || event.key === "U") {
			openUpload();
		} else if (event.key === "n" || event.key === "N") {
			openMkdir();
		}
	});

	document.addEventListener("click", function (event) {
		var item = event.target.closest(".menu [data-action]");

		if (item) {
			closeMenu(true);
			handleAction(item.dataset.action, item.dataset.name);
			return;
		}

		if (!event.target.closest(".menu")) {
			closeMenu();
		}
	});

	window.addEventListener("resize", function () {
		closeMenu();
	});
}

if (state) {
	initTheme();

	if (state.error) {
		renderErrorPage(state.error);
	} else if (state.loginRequired) {
		renderLoginPage();
	} else {
		bindEvents();
		renderPage();
	}
}
