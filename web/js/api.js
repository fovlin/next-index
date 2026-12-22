// api.js handles JSON requests, refresh and mutation flows.
import { state } from "./state.js";
import { toast, setFormError } from "./ui.js";
import { closeModal } from "./modal.js";
import { renderBody, renderFooter } from "./listing.js";

	// api calls a JSON API endpoint and rejects on HTTP errors.
	function api(path, options) {
		options = options || {};

		if (options.body) {
			options.headers = Object.assign({ "Content-Type": "application/json" }, options.headers || {});
		}

		return fetch(path, Object.assign({ credentials: "same-origin" }, options)).then(function (response) {
			return response
				.json()
				.catch(function () {
					return {};
				})
				.then(function (data) {
					if (!response.ok) {
						var error = new Error(data.error || "request failed (" + response.status + ")");
						error.status = response.status;
						throw error;
					}

					return data;
				});
		});
	}

	// refresh reloads the current directory listing from the server.
	function refresh() {
		var button = document.getElementById("refresh-btn");
		var spinner = button ? button.querySelector("svg") : null;

		if (spinner) {
			spinner.classList.add("spin");
		}

		return api("/@next-index/api/list?dir=" + encodeURIComponent(state.path))
			.then(function (result) {
				state.entries = Array.isArray(result.entries) ? result.entries : [];
				state.crumbs = Array.isArray(result.crumbs) ? result.crumbs : state.crumbs;

				var kept = {};

				state.entries.forEach(function (entry) {
					if (state.selection[entry.name]) {
						kept[entry.name] = true;
					}
				});

				state.selection = kept;

				renderBody();
				renderFooter();
				return result;
			})
			.catch(handleError)
			.finally(function () {
				if (spinner) {
					spinner.classList.remove("spin");
				}
			});
	}

	// reloadIfUnauthorized reloads on 401 and reports whether it handled the error.
	function reloadIfUnauthorized(error) {
		if (error.status !== 401) {
			return false;
		}

		window.location.reload();
		return true;
	}

	// handleError shows an error toast or handles an expired session.
	function handleError(error) {
		if (reloadIfUnauthorized(error)) {
			return;
		}

		toast("error", error.message || String(error));
	}

	// send submits a JSON mutation, closes the dialog, and refreshes.
	function send(url, body, message, options) {
		options = options || {};

		setFormError(options.error, "");

		if (options.button) {
			options.button.disabled = true;
			if (options.pending) {
				options.button.textContent = options.pending;
			}
		}

		return api(url, { method: "POST", body: JSON.stringify(body) })
			.then(function (result) {
				if (options.onSuccess) {
					options.onSuccess(result);
				}

				closeModal();
				toast("success", typeof message === "function" ? message(result) : message);
				return refresh();
			})
			.catch(function (error) {
				if (reloadIfUnauthorized(error)) {
					return;
				}

				if (options.error) {
					setFormError(options.error, error.message);
				} else {
					toast("error", error.message);
				}

				if (options.button) {
					options.button.disabled = false;
					if (options.idle) {
						options.button.textContent = options.idle;
					}
				}
			});
	}

export { api, refresh, reloadIfUnauthorized, send };
