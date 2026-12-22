// dialogs.js contains row menus, forms, auth pages and entry dialogs.
import { state, findEntry } from "./state.js";
import { icon, closeButton } from "./icons.js";
import { esc, formatSize, formatFull, setFormError, startDownload } from "./ui.js";
import { openModal, closeModal } from "./modal.js";
import { api, send } from "./api.js";
import { topbar, footer, main } from "./dom.js";
import { themeIcon, flipTheme, updateThemeButton } from "./theme.js";

	var activeMenu = null;
	var activeTrigger = null;

	// menuItemsMarkup returns button markup for menu items.
	function menuItemsMarkup(items, name) {
		return items
			.map(function (item) {
				var danger = item[3] ? ' class="danger"' : "";
				var nameAttr = name ? ' data-name="' + esc(name) + '"' : "";

				return '<button type="button" role="menuitem" tabindex="-1" data-action="' + item[0] + '"' + nameAttr + danger + ">" + icon(item[1]) + "<span>" + item[2] + "</span></button>";
			})
			.join("");
	}

	// menuKeydown moves focus between items and handles Escape and Tab.
	function menuKeydown(event) {
		var items = Array.prototype.slice.call(activeMenu.querySelectorAll('[role="menuitem"]'));
		var index = items.indexOf(document.activeElement);
		var next = null;

		if (event.key === "ArrowDown") {
			next = items[(index + 1) % items.length];
		} else if (event.key === "ArrowUp") {
			next = items[(index - 1 + items.length) % items.length];
		} else if (event.key === "Home") {
			next = items[0];
		} else if (event.key === "End") {
			next = items[items.length - 1];
		} else if (event.key === "Escape") {
			event.preventDefault();
			event.stopPropagation();
			closeMenu(true);
			return;
		} else if (event.key === "Tab") {
			var trigger = activeTrigger;
			closeMenu();
			if (trigger) {
				trigger.focus();
			}
			return;
		}

		if (next) {
			event.preventDefault();
			next.focus();
		}
	}

	// createMenu appends a menu and wires its keyboard navigation.
	function createMenu(className, label, html) {
		var menu = document.createElement("div");
		menu.className = "menu " + className;
		menu.setAttribute("role", "menu");
		menu.setAttribute("aria-label", label);
		menu.innerHTML = html;
		menu.style.left = "0px";
		menu.style.top = "0px";
		menu.addEventListener("keydown", menuKeydown);
		document.body.appendChild(menu);
		return menu;
	}

	// placeMenu positions a menu next to its trigger inside the viewport.
	function placeMenu(trigger, menu, alignRight) {
		var rect = trigger.getBoundingClientRect();
		var root = document.documentElement;
		var scrollX = window.scrollX;
		var scrollY = window.scrollY;
		var gap = 6;
		var margin = 8;
		var width = menu.offsetWidth;
		var height = menu.offsetHeight;
		var minLeft = scrollX + margin;
		var maxLeft = scrollX + root.clientWidth - width - margin;
		var minTop = scrollY + margin;
		var maxTop = scrollY + root.clientHeight - height - margin;
		var left = alignRight ? rect.right + scrollX - width : rect.left + scrollX;
		var top = rect.bottom + scrollY + gap;

		if (top > maxTop) {
			top = rect.top + scrollY - height - gap;
		}

		menu.style.left = Math.max(minLeft, Math.min(left, maxLeft)) + "px";
		menu.style.top = Math.max(minTop, Math.min(top, maxTop)) + "px";
	}

	// openActiveMenu sets menu state and focuses the first or last item.
	function openActiveMenu(trigger, menu, last) {
		activeMenu = menu;
		activeTrigger = trigger;
		trigger.setAttribute("aria-expanded", "true");

		var items = menu.querySelectorAll('[role="menuitem"]');

		if (items.length) {
			items[last ? items.length - 1 : 0].focus();
		}
	}

	// openMenu opens and positions the row action menu.
	function openMenu(button, last) {
		var name = button.dataset.menu;
		var entry = findEntry(name);

		if (!entry) {
			return;
		}

		if (!state.authenticated) {
			openDetails(entry);
			return;
		}

		if (activeTrigger === button) {
			closeMenu();
			return;
		}

		closeMenu();

		var menu = createMenu(
			"row-menu",
			"Actions for " + name,
			menuItemsMarkup([
				["details", "info", "Details"],
				["download", "download", "Download"],
				["rename", "pencil", "Rename"],
				["move", "move", "Move"],
				["copy", "copy", "Copy"],
				["delete", "trash", "Delete", true]
			], name)
		);

		placeMenu(button, menu, true);
		openActiveMenu(button, menu, last);
	}

	// openShellMenu toggles the topbar dropdown menu.
	function openShellMenu(button, last) {
		if (activeTrigger === button) {
			closeMenu();
			return;
		}

		closeMenu();

		var selecting = state.selecting;
		var menu = createMenu(
			"topbar-menu",
			"Menu",
			menuItemsMarkup([
				["download-folder", "download", "Download folder"],
				["mkdir", "folderPlus", "New folder"],
				["upload", "upload", "Upload files"],
				["toggle-selection", selecting ? "x" : "select", selecting ? "Done" : "Select files"]
			]) +
			'<div class="topbar-menu-sep" role="separator"></div>' +
			menuItemsMarkup([["logout", "logout", "Sign out", true]])
		);

		menu.id = "topbar-menu";
		placeMenu(button, menu, true);
		openActiveMenu(button, menu, last);
	}

	// closeMenu removes the active menu and optionally restores trigger focus.
	function closeMenu(restoreFocus) {
		if (activeMenu) {
			activeMenu.remove();
			activeMenu = null;
		}

		if (activeTrigger) {
			activeTrigger.setAttribute("aria-expanded", "false");

			if (restoreFocus) {
				activeTrigger.focus();
			}

			activeTrigger = null;
		}
	}

	// formDialog opens the shared single-field form dialog.
	function formDialog(options) {
		openModal(
			'<form id="dialog-form" novalidate>' +
			'<div class="dialog-head"><h2>' + options.title + "</h2>" +
			closeButton() + "</div>" +
			'<p class="sub">' + options.sub + "</p>" +
			'<div class="field"><label for="dialog-input">' + options.label + "</label>" +
			'<input class="input" id="dialog-input" autocomplete="off" spellcheck="false" value="' + esc(options.value || "") + '" placeholder="' + esc(options.placeholder || "") + '"></div>' +
			'<div class="form-error" id="dialog-error"></div>' +
			'<div class="dialog-actions"><button type="button" class="btn" data-close>Cancel</button>' +
			'<button type="submit" class="btn btn-primary">' + options.submit + "</button></div>" +
			"</form>"
		);

		var form = document.getElementById("dialog-form");
		var input = document.getElementById("dialog-input");
		var errorElement = document.getElementById("dialog-error");

		input.focus();

		form.addEventListener("submit", function (event) {
			event.preventDefault();

			var submitButton = form.querySelector('button[type="submit"]');
			if (submitButton.disabled) {
				return;
			}

			submitButton.disabled = true;
			Promise.resolve(options.run(input.value.trim(), errorElement)).finally(function () {
				submitButton.disabled = false;
			});
		});

		return input;
	}

	// confirmLogout opens the sign-out confirmation dialog.
	function confirmLogout() {
		openModal(
			'<div class="dialog-head"><h2>Sign out?</h2>' +
			closeButton() + "</div>" +
			'<p class="sub">You can sign back in at any time.</p>' +
			'<div class="dialog-actions"><button type="button" class="btn" data-close>Cancel</button>' +
			'<button type="button" class="btn btn-primary" id="confirm-logout">Sign out</button></div>'
		);

		document.getElementById("confirm-logout").addEventListener("click", function () {
			closeModal();
			logout();
		});
	}

	// loginFormMarkup returns the login form markup.
	function loginFormMarkup(closable) {
		return (
			'<form id="login-form" novalidate aria-label="Sign in">' +
			(closable
				? '<div class="dialog-head"><h2>Sign in</h2>' + closeButton() + "</div>"
				: "") +
			'<div class="field"><label for="login-user">Username</label>' +
			'<input class="input" id="login-user" name="username" autocomplete="username" autocapitalize="off" spellcheck="false"></div>' +
			'<div class="field"><label for="login-password">Password</label>' +
			'<div class="input-wrap">' +
			'<input class="input" id="login-password" name="password" type="password" autocomplete="current-password" autocapitalize="off">' +
			'<button type="button" class="input-reveal" id="login-reveal" aria-label="Show password">' + icon("eye") + "</button>" +
			"</div></div>" +
			'<div class="form-error" id="login-error"></div>' +
			'<div class="dialog-actions">' +
			(closable ? '<button type="button" class="btn" data-close>Cancel</button>' : "") +
			'<button type="submit" class="btn btn-primary" id="login-submit">Sign in</button></div>' +
			"</form>"
		);
	}

	// bindLoginForm wires the login form and password reveal button.
	function bindLoginForm() {
		var form = document.getElementById("login-form");
		var errorElement = document.getElementById("login-error");
		var submitButton = document.getElementById("login-submit");
		var userInput = document.getElementById("login-user");
		var passwordInput = document.getElementById("login-password");

		var revealButton = document.getElementById("login-reveal");

		revealButton.addEventListener("mousedown", function (event) {
			event.preventDefault();
		});

		revealButton.addEventListener("click", function () {
			var show = passwordInput.type === "password";

			passwordInput.type = show ? "text" : "password";
			revealButton.classList.toggle("on", show);
			revealButton.setAttribute("aria-label", show ? "Hide password" : "Show password");
		});

		userInput.value = state.username || "";

		if (passwordInput.value) {
			passwordInput.focus();
		} else {
			userInput.focus();
		}

		form.addEventListener("submit", function (event) {
			event.preventDefault();

			var username = userInput.value.trim();
			var password = passwordInput.value;

			setFormError(errorElement, "");
			submitButton.disabled = true;
			submitButton.textContent = "Signing in…";

			api("/@next-index/api/login", {
				method: "POST",
				body: JSON.stringify({ username: username, password: password })
			})
				.then(function () {
					closeModal();
					window.location.reload();
				})
				.catch(function (error) {
					setFormError(errorElement, error.message);
				})
				.finally(function () {
					submitButton.disabled = false;
					submitButton.textContent = "Sign in";
				});
		});
	}

	// openLogin opens the login dialog when needed.
	function openLogin() {
		if (state.authenticated) {
			return;
		}

		openModal(loginFormMarkup(true));
		bindLoginForm();
	}

	// requireLogin opens the login dialog and reports whether the action may continue.
	function requireLogin() {
		if (state.authenticated) {
			return true;
		}

		openLogin();
		return false;
	}

	// renderDialogPage renders a standalone centered dialog page.
	function renderDialogPage(className, content) {
		document.body.classList.add("dialog-page");
		topbar.innerHTML = "";
		footer.innerHTML = "";
		main.innerHTML = '<div class="dialog ' + className + '">' + content + "</div>";
	}

	// renderLoginPage renders the full-page login screen.
	function renderLoginPage() {
		renderDialogPage(
			"login-card",
			'<button type="button" class="icon-btn login-theme" id="login-theme" title="Toggle theme" aria-label="Toggle theme">' +
				themeIcon() +
				"</button>" +
				'<div class="login-brand"><img class="login-mark" src="/@next-index/assets/favicon.svg" alt="">' +
				"<span>" + esc(state.site || "NEXT_INDEX") + "</span></div>" +
				loginFormMarkup(false)
		);

		bindLoginForm();

		var loginTheme = document.getElementById("login-theme");

		loginTheme.addEventListener("click", function () {
			flipTheme();
			updateThemeButton();
		});
	}

	// renderErrorPage renders a page-level HTTP error.
	function renderErrorPage(error) {
		renderDialogPage(
			"error-dialog",
			'<div class="error-code">' + esc(error.status) + "</div>" +
				"<h2>" + esc(error.title) + "</h2>" +
				'<p class="sub">' + esc(error.message) + "</p>" +
				'<div class="dialog-actions"><a class="btn btn-primary" href="/">Back to root</a></div>'
		);
	}

	// logout signs out and reloads the current page.
	function logout() {
		api("/@next-index/api/logout", { method: "POST" })
			.catch(function () {
				return {};
			})
			.then(function () {
				window.location.reload();
			});
	}

	// openMkdir opens the new-folder dialog.
	function openMkdir() {
		if (!requireLogin()) {
			return;
		}

		formDialog({
			title: "New folder",
			sub: "Create a folder inside <b>" + esc(state.path) + "</b>",
			label: "Folder name",
			placeholder: "untitled folder",
			submit: "Create",
			run: function (name, error) {
				return send("/@next-index/api/mkdir", { dir: state.path, name: name }, "Created folder \u201c" + name + "\u201d", { error: error });
			}
		});
	}

	// downloadEntry starts a file or folder download.
	function downloadEntry(entry) {
		startDownload(entry.href);
	}

	// openDetails opens the entry details dialog.
	function openDetails(entry) {
		var rows = [
			["Name", esc(entry.name)],
			["Kind", esc(entry.kind === "dir" ? "Folder" : entry.ext ? entry.ext.toUpperCase() + " file" : "File")],
			["Size", entry.kind === "dir" ? "-" : esc(formatSize(entry.size)) + ' <span class="muted">(' + esc(entry.size) + " bytes)</span>"],
			["Modified", esc(formatFull(entry.mod))],
			["Location", esc(state.path + entry.name)]
		];

		if (entry.link && entry.target) {
			rows.push(["Links to", esc(entry.target)]);
		}

		var body = rows.map(function (row) {
			return "<div><dt>" + row[0] + "</dt><dd>" + row[1] + "</dd></div>";
		}).join("");

		var actions = "";

		if (entry.kind !== "dir" || state.authenticated) {
			actions = '<button type="button" class="btn btn-primary" id="detail-download">' + icon("download") + "<span>Download</span></button>";
		}

		openModal(
			'<div class="dialog-head"><div><h2>' + esc(entry.name) + "</h2></div>" +
			closeButton() + "</div>" +
			'<dl class="detail-list">' + body + "</dl>" +
			'<div class="dialog-actions"><button type="button" class="btn" data-close>Close</button>' + actions + "</div>"
		);

		var downloadButton = document.getElementById("detail-download");

		if (downloadButton) {
			downloadButton.addEventListener("click", function () {
				downloadEntry(entry);
			});
		}
	}

	// openRename opens the rename dialog.
	function openRename(entry) {
		if (!requireLogin()) {
			return;
		}

		var input = formDialog({
			title: "Rename",
			sub: "Rename <b>" + esc(entry.name) + "</b> in this folder.",
			label: "New name",
			value: entry.name,
			submit: "Rename",
			run: function (name, error) {
				return send("/@next-index/api/rename", { dir: state.path, from: entry.name, to: name }, function (result) {
					return "Renamed to \u201c" + result.name + "\u201d";
				}, { error: error });
			}
		});

		input.select();
	}

	// openTransfer opens the copy or move dialog.
	function openTransfer(kind, names) {
		if (!names.length || !requireLogin()) {
			return;
		}

		var copying = kind === "copy";
		var single = names.length === 1;

		var input = formDialog({
			title: copying ? "Copy" : "Move",
			sub: single ? "<b>" + esc(names[0]) + "</b> \u2014 the folder to " + (copying ? "copy" : "move") + " it into." : "<b>" + names.length + "</b> items \u2014 the destination folder.",
			label: "Destination folder",
			value: state.path,
			submit: copying ? "Copy" : "Move",
			run: function (to, error) {
				return send("/@next-index/api/" + kind, { from: state.path, to: to, names: names }, (copying ? "Copied " : "Moved ") + (single ? "\u201c" + names[0] + "\u201d" : names.length + " items"), {
					error: error,
					onSuccess: function () {
						state.selection = {};
						state.selecting = false;
					}
				});
			}
		});

		input.setSelectionRange(input.value.length, input.value.length);
	}

	// openDelete opens the delete confirmation dialog.
	function openDelete(names) {
		if (!names.length || !requireLogin()) {
			return;
		}

		var single = names.length === 1;
		var entry = single ? findEntry(names[0]) : null;
		var preview = names
			.map(function (name) {
				return '<div class="delete-name">' + esc(name) + "</div>";
			})
			.join("");

		openModal(
			'<div class="dialog-head"><div><h2>Delete ' + (single ? (entry && entry.kind === "dir" ? "folder" : "file") : names.length + " items") + "?</h2></div>" +
			closeButton() + "</div>" +
			'<p class="sub">This action cannot be undone.</p>' +
			'<div class="delete-target">' + preview + "</div>" +
			'<div class="dialog-actions"><button type="button" class="btn" data-close>Cancel</button>' +
			'<button type="button" class="btn btn-danger" id="confirm-delete">Delete</button></div>'
		);

		document.getElementById("confirm-delete").addEventListener("click", function () {
			send("/@next-index/api/delete", { dir: state.path, names: names }, single ? "Deleted \u201c" + names[0] + "\u201d" : "Deleted " + names.length + " items", {
				button: this,
				pending: "Deleting\u2026",
				idle: "Delete",
				onSuccess: function () {
					state.selection = {};
					state.selecting = false;
				}
			});
		});
	}

export { openMenu, openShellMenu, closeMenu, confirmLogout, openLogin, requireLogin, renderLoginPage, renderErrorPage, openMkdir, downloadEntry, openDetails, openRename, openTransfer, openDelete };
