// upload.js handles the upload queue and XHR progress.
import { state } from "./state.js";
import { icon, closeButton } from "./icons.js";
import { esc, formatSize, plural, toast } from "./ui.js";
import { openModal, closeModal, setModalOnClose } from "./modal.js";
import { requireLogin } from "./dialogs.js";
import { reloadIfUnauthorized, refresh } from "./api.js";

var activeUploads = [];
var uploadCancelled = false;

	// openUpload opens the upload dialog and wires file selection.
	function openUpload() {
		if (!requireLogin()) {
			return;
		}

		if (state.uploading) {
			toast("error", "An upload is still running");
			return;
		}

		state.uploads = [];

		openModal(
			'<div class="dialog-head"><h2>Upload files</h2>' +
			closeButton() + "</div>" +
			'<p class="sub">Files go to <b>' + esc(state.path) + "</b></p>" +
			'<div class="dropzone" id="dropzone">' + icon("upload") +
			"<div><b>Choose files to upload</b></div>" +
			"<span>" + (state.maxUploadMB > 0 ? "Up to " + state.maxUploadMB + " MB per upload" : "No upload limit") + "</span></div>" +
			'<input type="file" id="file-input" multiple hidden>' +
			'<div class="file-list" id="file-list"></div>' +
			'<div class="upload-meta"><label class="checkbox"><input type="checkbox" id="overwrite-checkbox"> Replace existing files</label>' +
			'<span id="upload-summary"></span></div>' +
			'<div class="dialog-actions"><button type="button" class="btn" id="cancel-upload">Cancel</button>' +
			'<button type="button" class="btn btn-primary" id="start-upload" disabled>Upload</button></div>',
			"wide"
		);

		var dropzone = document.getElementById("dropzone");
		var fileInput = document.getElementById("file-input");
		var fileList = document.getElementById("file-list");
		var startButton = document.getElementById("start-upload");

		dropzone.addEventListener("click", function () {
			if (!state.uploading) {
				fileInput.click();
			}
		});

		fileInput.addEventListener("change", function () {
			addUploads(fileInput.files);
			fileInput.value = "";
		});

		fileList.addEventListener("click", function (event) {
			var removeButton = event.target.closest("[data-remove]");

			if (!removeButton || state.uploading) {
				return;
			}

			event.stopPropagation();
			state.uploads.splice(Number(removeButton.dataset.remove), 1);
			renderUploadFiles();
		});

		startButton.addEventListener("click", startUpload);

		setModalOnClose(cancelUploads);

		document.getElementById("cancel-upload").addEventListener("click", closeModal);

		renderUploadFiles();

		// addUploads adds files from a FileList to the upload queue.
		function addUploads(files) {
			if (!files || files.length === 0) {
				return;
			}

			Array.from(files).forEach(function (file) {
				var added = state.uploads.some(function (item) {
					return item.name === file.name && item.size === file.size && item.lastModified === file.lastModified;
				});

				if (added) {
					return;
				}

				state.uploads.push(file);
			});

			renderUploadFiles();
		}
	}

	// cancelUploads aborts in-flight uploads when the dialog closes.
	function cancelUploads() {
		if (!state.uploading) {
			return;
		}

		uploadCancelled = true;
		state.uploads = [];

		activeUploads.slice().forEach(function (request) {
			request.abort();
		});

		activeUploads = [];
	}

	// renderUploadFiles renders the upload queue and progress rows.
	function renderUploadFiles() {
		var fileList = document.getElementById("file-list");
		var startButton = document.getElementById("start-upload");
		var summary = document.getElementById("upload-summary");

		if (!fileList) {
			return;
		}

		fileList.innerHTML = state.uploads
			.map(function (item, index) {
				var label = item.name;

				return (
					'<div class="file-row" data-index="' + index + '">' +
					'<span class="fname" title="' + esc(label) + '">' + esc(label) + "</span>" +
					'<span class="fsize">' + formatSize(item.size) + "</span>" +
					'<div class="file-progress"><span></span></div>' +
					'<button type="button" class="row-action" data-remove="' + index + '" title="Remove" aria-label="Remove"' + (state.uploading ? " disabled" : "") + ">" + icon("x") + "</button>" +
					"</div>"
				);
			})
			.join("");

		var total = state.uploads.reduce(function (sum, item) {
			return sum + item.size;
		}, 0);

		summary.textContent = state.uploads.length === 0 ? "No files selected" : state.uploads.length + " " + plural(state.uploads.length, "file", "files") + " · " + formatSize(total);
		startButton.disabled = state.uploads.length === 0 || state.uploading;
		startButton.textContent = state.uploading ? "Uploading…" : "Upload";
	}

	// startUpload uploads queued files one at a time and refreshes.
	function startUpload() {
		if (state.uploading || state.uploads.length === 0) {
			return;
		}

		state.uploading = true;
		uploadCancelled = false;

		var startButton = document.getElementById("start-upload");
		var overwriteCheckbox = document.getElementById("overwrite-checkbox");
		var overwrite = overwriteCheckbox ? overwriteCheckbox.checked : false;
		var fileInput = document.getElementById("file-input");

		if (fileInput) {
			fileInput.disabled = true;
		}
		if (overwriteCheckbox) {
			overwriteCheckbox.disabled = true;
		}

		renderUploadFiles();

		var success = 0;
		var failed = 0;
		var sent = 0;
		var loaded = {};
		var totalBytes = state.uploads.reduce(function (sum, item) {
			return sum + item.size;
		}, 0);
		var summary = document.getElementById("upload-summary");

		var chain = Promise.resolve();

		state.uploads.forEach(function (item, index) {
			chain = chain.then(function () {
				if (uploadCancelled) {
					return;
				}

				var row = document.querySelector('.file-row[data-index="' + index + '"]');
				var progress = row ? row.querySelector(".file-progress span") : null;
				var sizeCell = row ? row.querySelector(".fsize") : null;
				var label = item.name;

				return uploadFile(item, state.path, overwrite, function (done, total) {
					if (progress) {
						progress.style.width = Math.round((done / total) * 100) + "%";
					}

					if (sizeCell) {
						sizeCell.textContent = formatSize(done) + " / " + formatSize(total);
					}

					sent += done - (loaded[index] || 0);
					loaded[index] = done;

					if (summary) {
						summary.textContent = formatSize(sent) + " / " + formatSize(totalBytes);
					}
				})
					.then(function (result) {
						var uploaded = result.files && result.files[0];

						if (uploaded && uploaded.ok === false) {
							throw new Error(uploaded.error || "upload failed");
						}

						success++;
						if (row) {
							row.classList.add("done");
						}
						if (progress) {
							progress.style.width = "100%";
						}
						if (sizeCell) {
							sizeCell.textContent = formatSize(item.size);
						}
					})
					.catch(function (error) {
						if (error.cancelled || reloadIfUnauthorized(error)) {
							return;
						}

						failed++;
						if (row) {
							row.classList.add("failed");
						}
						if (progress) {
							progress.style.width = "100%";
						}
						if (sizeCell) {
							sizeCell.textContent = formatSize(item.size);
						}
						toast("error", label + ": " + error.message);
					});
			});
		});

		chain.then(function () {
			state.uploading = false;
			state.uploads = [];
			startButton.disabled = true;
			startButton.textContent = "Upload";

			if (summary) {
				summary.textContent = "No files selected";
			}

			closeModal();

			if (!uploadCancelled) {
				if (success > 0) {
					toast("success", "Uploaded " + success + " " + plural(success, "file", "files"));
				}

				if (failed > 0 && success === 0) {
					toast("error", "No files were uploaded.");
				}
			}

			refresh();
		});
	}

	// uploadFile uploads one file with progress via XMLHttpRequest.
	function uploadFile(file, targetPath, overwrite, onProgress) {
		return new Promise(function (resolve, reject) {
			var request = new XMLHttpRequest();
			var settled = false;
			var query = "?dir=" + encodeURIComponent(targetPath) + (overwrite ? "&overwrite=1" : "");

			// settle settles the upload promise once and unregisters the request.
			function settle(fn, value) {
				if (settled) {
					return;
				}

				settled = true;
				activeUploads = activeUploads.filter(function (item) {
					return item !== request;
				});
				fn(value);
			}

			request.open("POST", "/@next-index/api/upload" + query);
			request.withCredentials = true;

			request.upload.addEventListener("progress", function (event) {
				if (event.lengthComputable && onProgress) {
					onProgress(event.loaded, event.total);
				}
			});

			request.addEventListener("load", function () {
				var data = {};

				try {
					data = JSON.parse(request.responseText);
				} catch (error) {
					/* ignore */
				}

				if (request.status >= 200 && request.status < 300) {
					settle(resolve, data);
					return;
				}

				var error = new Error(data.error || "upload failed (" + request.status + ")");
				error.status = request.status;
				settle(reject, error);
			});

			request.addEventListener("error", function () {
				settle(reject, new Error("network error"));
			});

			request.addEventListener("abort", function () {
				var error = new Error("cancelled");
				error.cancelled = true;
				settle(reject, error);
			});

			var form = new FormData();
			form.append("file", file, file.name);

			activeUploads.push(request);
			request.send(form);
		});
	}

export { openUpload };
