// listing.js renders the topbar, folder listing, selection and sorting.
import { state, selected, parentEntry, SORT_KEY, storageSet } from "./state.js";
import { icon, iconButton, typeOf } from "./icons.js";
import { esc, formatSize, formatDate } from "./ui.js";
import { themeIcon } from "./theme.js";
import { topbar, footer, crumbsRoot, barRoot, summaryRoot, summaryActions, listing } from "./dom.js";

	// visibleEntries returns entries sorted with folders first.
	function visibleEntries() {
		var entries = state.entries.slice();

		entries.sort(function (left, right) {
			var leftDir = left.kind === "dir";
			var rightDir = right.kind === "dir";

			if (leftDir !== rightDir) {
				return leftDir ? -1 : 1;
			}

			var result = 0;

			if (state.sort.key === "name") {
				result = left.name.localeCompare(right.name, undefined, { numeric: true, sensitivity: "base" });
			} else if (state.sort.key === "size") {
				result = (left.size || 0) - (right.size || 0);
			} else {
				result = (left.mod || 0) - (right.mod || 0);
			}

			return result * state.sort.dir;
		});


		return entries;
	}

	// selectMarkup returns the row checkbox markup for selection mode.
	function selectMarkup(entry) {
		if (!state.selecting || entry.kind === "parent") {
			return "";
		}

		return '<input type="checkbox" data-select="' + esc(entry.name) + '"' + (state.selection[entry.name] ? " checked" : "") + ' aria-label="Select ' + esc(entry.name) + '">';
	}

	// renderCrumbs renders the breadcrumb navigation.
	function renderCrumbs() {
		var crumbs = state.crumbs
			.map(function (crumb, index) {
				var isLast = index === state.crumbs.length - 1;
				var isRoot = index === 0;
				var inner = (isRoot ? icon("home") : "") + esc(crumb.name);

				if (isLast) {
					return '<span class="crumb current">' + inner + "</span>";
				}

				return '<a class="crumb" href="' + esc(crumb.href) + '">' + inner + "</a>";
			})
			.join('<span class="crumb-sep">' + icon("chevronRight") + "</span>");

		if (!crumbs) {
			crumbs = '<span class="crumb current">' + icon("home") + "root</span>";
		}

		crumbsRoot.innerHTML = crumbs;
	}

	// renderTopbar renders the brand, refresh, theme, and auth controls.
	function renderTopbar() {
		var authMarkup = state.authenticated
			? '<button class="btn" id="logout-btn" title="Sign out" aria-label="Sign out">' + icon("logout") + "<span>Sign out</span></button>"
			: '<button class="btn btn-primary" id="login-btn" title="Sign in" aria-label="Sign in">' + icon("login") + "<span>Sign in</span></button>";

		topbar.innerHTML =
			'<div class="topbar-inner">' +
			'<a class="brand" href="/" aria-label="Home">' +
			'<span class="brand-mark">' + icon("layers") + "</span>" +
			'<span class="brand-name">' + esc(state.site || "NEXT_INDEX") + "</span>" +
			'<span class="brand-version">v' + esc(state.version) + "</span>" +
			"</a>" +
			'<div class="topbar-actions">' +
			'<div class="topbar-controls">' +
			'<button class="icon-btn" id="refresh-btn" title="Refresh" aria-label="Refresh">' + icon("refresh") + "</button>" +
			'<button class="icon-btn" id="theme-btn" title="Toggle theme" aria-label="Toggle theme">' + themeIcon() + "</button>" +
			"</div>" +
			authMarkup +
			"</div>" +
			"</div>";
	}

	// renderSummary renders the folder toolbar and batch selection bar.
	function renderSummary() {
		barRoot.classList.toggle("selecting", state.selecting);

		var names = selected();

		var tools = state.authenticated
			? iconButton("download-folder", "download", "Download folder") +
				iconButton("mkdir", "folderPlus", "New folder") +
				iconButton("toggle-selection", "select", "Select files", state.selecting ? "active" : "", ' aria-pressed="' + state.selecting + '"') +
				iconButton("upload", "upload", "Upload files")
			: "";

		var batch = "";

		if (state.selecting) {
			batch = '<div class="batch">' +
				(names.length
					? '<button class="btn btn-sm" data-action="batch-copy">' + icon("copy") + "<span>Copy</span></button>" +
						'<button class="btn btn-sm" data-action="batch-move">' + icon("move") + "<span>Move</span></button>" +
						'<button class="btn btn-sm" data-action="batch-delete">' + icon("trash") + "<span>Delete</span></button>"
					: "<span>Select items</span>") +
				iconButton("toggle-selection", "x", "Done") +
				"</div>";
		}

		summaryRoot.innerHTML = batch;
		summaryActions.innerHTML = tools;
	}

	// renderListing renders the current listing or an empty state.
	function renderListing() {
		var entries = visibleEntries();

		listing.classList.toggle("viewing", !state.selecting);
		listing.classList.toggle("selecting", state.selecting);

		if (state.entries.length === 0) {
			listing.innerHTML =
				'<div class="empty"><div class="empty-icon">' + icon("folderOpen") + "</div>" +
				"<h2>This folder is empty</h2>" +
				"<p>Nothing here yet. Upload a file to get started.</p>" +
				"<div>" +
				(parentEntry() ? '<button class="btn" data-action="back">' + icon("parent") + "<span>Back</span></button>" : "") +
				(state.authenticated
					? '<button class="btn btn-primary" data-action="upload">' + icon("upload") + "<span>Upload files</span></button>"
					: '<button class="btn btn-primary" data-action="login">' + icon("login") + "<span>Sign in to upload</span></button>") +
				"</div></div>";
			return;
		}

		listing.innerHTML = tableMarkup(entries);
	}

	// tableMarkup returns the table markup for the visible entries.
	function tableMarkup(entries) {
		var sorted = state.sort;

		// header returns one sortable column header.
		function header(key, label, className) {
			var isSorted = sorted.key === key;
			var classes = "th col-" + className + (isSorted ? " sorted" : "") + (isSorted && sorted.dir < 0 ? " desc" : "");

			return (
				'<div class="' + classes + '" role="columnheader">' +
				'<button class="sort-btn" data-sort="' + key + '">' + label + icon("arrowUp", "arrow") + "</button>" +
				"</div>"
			);
		}

		var parent = parentEntry();
		var lastPage = parent ? rowMarkup(parent) : "";
		var rows = lastPage + entries.map(rowMarkup).join("");

		return (
			'<div class="table" role="table">' +
			'<div class="table-head" role="row">' +
			(state.selecting ? '<div class="th col-select" role="columnheader">' + selectAllMarkup(entries) + "</div>" : "") +
			header("name", "Name", "name") +
			header("size", "Size", "size") +
			header("mod", "Modified", "time") +
			'<div class="th col-actions" role="columnheader"></div>' +
			"</div>" +
			'<div class="table-body" role="rowgroup">' + rows + "</div>" +
			"</div>"
		);
	}

	// allSelected reports whether all visible entries are selected.
	function allSelected(entries) {
		return (
			entries.length > 0 &&
			entries.every(function (entry) {
				return state.selection[entry.name];
			})
		);
	}

	// selectAllMarkup returns the select-all checkbox markup.
	function selectAllMarkup(entries) {
		var checked = allSelected(entries);

		return '<input type="checkbox" id="select-all" aria-label="Select all"' + (checked ? " checked" : "") + ">";
	}

	// rowMarkup returns one listing row as a link plus actions cell.
	function rowMarkup(entry) {
		var iconName = typeOf(entry);
		var iconClass = entry.kind === "dir" || entry.kind === "parent" ? " icon-dir" : "";
		var size = entry.kind === "file" ? formatSize(entry.size) : "—";
		var link = state.selecting ? ["div", ""] : ["a", ' href="' + esc(entry.href) + '"'];

		return (
			'<div class="row' + (state.selection[entry.name] ? " selected" : "") + '" role="row" data-name="' + esc(entry.name) + '">' +
			(state.selecting ? '<div class="col-select" role="cell">' + selectMarkup(entry) + "</div>" : "") +
			'<div class="row-main" role="cell" aria-colspan="3">' +
			'<' + link[0] + ' class="entry"' + link[1] + '>' +
			'<span class="entry-main">' +
			'<span class="entry-icon' + iconClass + '">' + icon(iconName) + "</span>" +
			'<span class="entry-name" title="' + esc(entry.name) + '">' + esc(entry.name) + "</span>" +
			(entry.link ? '<span class="badge">link</span>' : "") +
			"</span>" +
			'<span class="col-size size" title="' + (entry.kind === "file" ? entry.size + " bytes" : "") + '">' + size + "</span>" +
			'<span class="col-time time">' + esc(formatDate(entry.mod)) + "</span>" +
			"</" + link[0] + ">" +
			"</div>" +
			'<div class="col-actions" role="cell">' + menuMarkup(entry) + "</div>" +
			"</div>"
		);
	}

	// menuMarkup returns the row action button when available.
	function menuMarkup(entry) {
		if (state.selecting || entry.kind === "parent") {
			return "";
		}

		return '<button class="row-action" data-menu="' + esc(entry.name) + '" aria-label="More">' + icon("more") + "</button>";
	}

	// renderFooter renders the auth status footer.
	function renderFooter() {
		var status = state.authenticated ? '<span class="status-dot" title="Signed in"></span>' : '<span class="status-dot locked" title="Not signed in"></span>';
		var location = state.authenticated ? "signed in as: " + esc(state.username) : "sign in to manage files";

		footer.innerHTML =
			'<div class="footer-side">' + status + '<span class="mono">' + location + "</span></div>";
	}

	// renderBody renders the summary and listing.
	function renderBody() {
		renderSummary();
		renderListing();
	}

	// renderPage renders the full page shell.
	function renderPage() {
		renderTopbar();
		renderCrumbs();
		renderBody();
		renderFooter();
	}

	// toggleSelection toggles selection mode and clears selection when leaving.
	function toggleSelection() {
		state.selecting = !state.selecting;

		if (!state.selecting) {
			state.selection = {};
		}

		renderBody();
	}

	// syncSelectAll syncs the select-all checkbox state.
	function syncSelectAll() {
		var checkbox = document.getElementById("select-all");

		if (!checkbox) {
			return;
		}

		var entries = visibleEntries();
		var picked = entries.filter(function (entry) {
			return state.selection[entry.name];
		}).length;

		checkbox.checked = entries.length > 0 && picked === entries.length;
		checkbox.indeterminate = picked > 0 && picked < entries.length;
	}

	// markRow updates one row's selected state and checkbox.
	function markRow(item, selected) {
		item.classList.toggle("selected", selected);

		var checkbox = item.querySelector("[data-select]");

		if (checkbox) {
			checkbox.checked = selected;
		}
	}

	// markRows updates the selected state for rows with a given name.
	function markRows(name, selected) {
		listing.querySelectorAll(".row[data-name]").forEach(function (item) {
			if (item.dataset.name === name) {
				markRow(item, selected);
			}
		});
	}

	// setSelected sets one entry's selection and refreshes the UI.
	function setSelected(name, selected) {
		if (selected) {
			state.selection[name] = true;
		} else {
			delete state.selection[name];
		}

		markRows(name, selected);
		syncSelectAll();
		renderSummary();
	}

	// toggleSelect toggles one entry's selection.
	function toggleSelect(name) {
		setSelected(name, !state.selection[name]);
	}

	// toggleSelectAll selects or clears all visible entries.
	function toggleSelectAll() {
		var entries = visibleEntries();
		var all = allSelected(entries);

		state.selection = {};

		if (!all) {
			entries.forEach(function (entry) {
				state.selection[entry.name] = true;
			});
		}

		listing.querySelectorAll(".row[data-name]").forEach(function (item) {
			markRow(item, !!state.selection[item.dataset.name]);
		});

		syncSelectAll();
		renderSummary();
	}

	// toggleSort cycles the sort column/direction and re-renders.
	function toggleSort(key) {
		if (state.sort.key === key) {
			state.sort.dir *= -1;
		} else {
			state.sort = { key: key, dir: key === "mod" ? -1 : 1 };
		}

		storageSet(SORT_KEY, JSON.stringify(state.sort));
		renderListing();
	}

export { renderFooter, renderBody, renderPage, toggleSelection, setSelected, toggleSelect, toggleSelectAll, toggleSort };
