// modal.js owns shared modal open/close behaviour.
import { modalRoot } from "./dom.js";

var modalOnClose = null;

	// openModal renders a modal dialog and focuses its first field.
	function openModal(html, className) {
		closeModal();

		modalRoot.innerHTML =
			'<div class="overlay"><div class="dialog ' + (className || "") + '" role="dialog" aria-modal="true">' + html + "</div></div>";

		document.body.classList.add("modal-open");

		modalRoot.querySelectorAll("[data-close]").forEach(function (element) {
			element.addEventListener("click", closeModal);
		});

		var focusTarget = modalRoot.querySelector("input:not([type=hidden]), textarea, button.btn-primary");

		if (focusTarget) {
			setTimeout(function () {
				focusTarget.focus();
			}, 30);
		}
	}

	// closeModal closes the modal and runs its close hook.
	function closeModal() {
		modalRoot.innerHTML = "";
		document.body.classList.remove("modal-open");

		if (modalOnClose) {
			var hook = modalOnClose;
			modalOnClose = null;
			hook();
		}
	}

function setModalOnClose(hook) {
	modalOnClose = hook;
}

export { openModal, closeModal, setModalOnClose };
