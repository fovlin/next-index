// ui.js contains escaping, formatting, toast and download helpers.
import { icon } from "./icons.js";
import { toastRoot } from "./dom.js";

var LOCALE = "en-US";

	// esc escapes a value for safe interpolation into HTML.
	function esc(value) {
		return String(value).replace(/[&<>"']/g, function (char) {
			return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[char];
		});
	}

	// formatSize formats a byte count using binary units.
	function formatSize(bytes) {
		if (!bytes) {
			return "0 B";
		}

		var units = ["B", "KB", "MB", "GB", "TB", "PB"];
		var value = bytes;
		var index = 0;

		while (value >= 1024 && index < units.length - 1) {
			value /= 1024;
			index++;
		}

		return (index === 0 ? String(value) : value.toFixed(1)) + " " + units[index];
	}

	// formatDate formats a Unix timestamp as a short date.
	function formatDate(unix) {
		return new Date(unix * 1000).toLocaleDateString(LOCALE, {
			year: "numeric",
			month: "2-digit",
			day: "2-digit"
		});
	}

	// formatFull formats a Unix timestamp as a full date and time.
	function formatFull(unix) {
		return new Date(unix * 1000).toLocaleString(LOCALE, {
			year: "numeric",
			month: "2-digit",
			day: "2-digit",
			hour: "2-digit",
			minute: "2-digit",
			second: "2-digit",
			hour12: false
		});
	}

	// plural picks singular or plural wording for a count.
	function plural(count, singular, many) {
		return count === 1 ? singular : many;
	}

	// toast shows a transient success or error toast.
	function toast(type, message) {
		var element = document.createElement("div");
		element.className = "toast " + type;
		element.innerHTML = icon(type === "success" ? "check" : "alert") + "<span>" + esc(message) + "</span>";
		toastRoot.appendChild(element);

		setTimeout(function () {
			element.classList.add("leaving");
			setTimeout(function () {
				element.remove();
			}, 220);
		}, 3600);
	}

	// setFormError sets or clears a form error message.
	function setFormError(element, message) {
		if (!element) {
			return;
		}

		element.innerHTML = message ? "<p>" + esc(message) + "</p>" : "";
	}

	// startDownload appends the download flag and navigates to the target.
	function startDownload(href) {
		var url = new URL(href, window.location.href);
		url.searchParams.set("download", "1");
		window.location.href = url.href;
	}

export { esc, formatSize, formatDate, formatFull, plural, toast, setFormError, startDownload };
