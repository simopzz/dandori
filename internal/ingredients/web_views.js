{
	// A delete marked data-deleted-closes closes that sheet once it is deleted and hands the
	// focus to the search data-deleted-focuses names, once the step asking first has closed
	// too, as each closing hands it back to what opened it, which went with them.
	document.addEventListener("htmx:after:swap", (e) => {
		const form = e.target.closest?.("[data-deleted-closes]");
		if (!form || e.detail.ctx.response?.status >= 400) return;
		const search = () =>
			document
				.getElementById(form.dataset.deletedFocuses)
				?.querySelector("input")
				?.focus();
		const asks = form.closest("dialog");
		document.getElementById(form.dataset.deletedCloses)?.close();
		if (asks?.open) asks.addEventListener("close", search, { once: true });
		else search();
	});

	// A list marked data-keeps-focus, listed again, keeps the focus on its line, or hands it
	// to the search it names when that line no longer matches. A swap a line starts, opening
	// its sheet, bubbles here too, and isn't the list's.
	const listed = (e) => {
		const list = e.target.closest?.("[data-keeps-focus]");
		return list && e.detail.ctx.target === list ? list : null;
	};
	document.addEventListener("htmx:before:swap", (e) => {
		const list = listed(e);
		if (!list) return;
		const at = document.activeElement;
		list.focused = list.contains(at) ? at.getAttribute("href") : "";
	});
	document.addEventListener("htmx:after:swap", (e) => {
		const list = listed(e);
		if (!list?.focused) return;
		const href = list.focused;
		list.focused = "";
		const line = [...list.querySelectorAll("a.ingredient-line")].find(
			(a) => a.getAttribute("href") === href,
		);
		(
			line ??
			document.getElementById(list.dataset.keepsFocus)?.querySelector("input")
		)?.focus();
	});
}
