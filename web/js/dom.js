// dom.js owns the shared page shell and DOM references.
var topbar = document.getElementById("topbar");
var main = document.getElementById("main");
var footer = document.getElementById("footer");
var toastRoot = document.getElementById("toast-root");
var modalRoot = document.getElementById("modal-root");

main.innerHTML =
	'<div class="bar">' +
	'<nav class="crumbs" id="crumbs" aria-label="Breadcrumb"></nav>' +
	'<div class="summary-actions" id="summary-actions"></div>' +
	'<div class="summary" id="summary"></div>' +
	"</div>" +
	'<div class="viewing" id="listing"></div>';

var crumbsRoot = document.getElementById("crumbs");
var barRoot = document.querySelector(".bar");
var summaryRoot = document.getElementById("summary");
var summaryActions = document.getElementById("summary-actions");
var listing = document.getElementById("listing");

export { topbar, main, footer, toastRoot, modalRoot, crumbsRoot, barRoot, summaryRoot, summaryActions, listing };
