if ("serviceWorker" in navigator) navigator.serviceWorker.register("/sw.js");

// ---- Layout: the busy button, the page's lang and the Notices (#658) ----

// A pressed button, the form's submitter or the button itself, is aria-busy once its
// request has taken 300 ms (the busy bar's delay in app.css) until it ends. CSS can't
// tell which button was pressed.
document.addEventListener("htmx:before:request", (e) => {
	const ctx = e.detail.ctx;
	const source = ctx.sourceElement;
	const button =
		ctx.sourceEvent?.submitter || (source.matches("button") ? source : null);
	if (!button) return;
	const timer = setTimeout(() => button.setAttribute("aria-busy", "true"), 300);
	source.addEventListener(
		"htmx:finally:request",
		() => {
			clearTimeout(timer);
			button.removeAttribute("aria-busy");
		},
		{ once: true },
	);
});

// A boosted swap replaces the body, not <html>, whose lang would stay the last page's:
// wrong for a screen reader.
document.addEventListener("htmx:after:swap", () => {
	const lang = document.querySelector("[data-lang]")?.dataset.lang;
	if (lang) document.documentElement.lang = lang;
});

// The Notices rise into the top layer, over an open sheet, and each goes when its time
// runs out (its animation's end in app.css) or its Close is pressed. A sheet open makes
// the rest of the page inert, so they go into the top one, keeping their time. They go
// before a swap adds one, so a screen reader hears it in a live region already in place.
{
	const top = () =>
		document.activeElement?.closest("dialog:modal") ??
		[...document.querySelectorAll("dialog:modal")].pop();
	// place puts the Notices in `host`, the top sheet or body, keeping their time.
	const place = (host = top() ?? document.body) => {
		const box = document.getElementById("notices");
		if (!box || box.parentElement === host) return box;
		const times = box
			.getAnimations({ subtree: true })
			.map((a) => [a.effect.target, a.animationName, a.currentTime]);
		host.append(box);
		for (const a of box.getAnimations({ subtree: true })) {
			const kept = times.find(
				([target, name]) =>
					target === a.effect.target && name === a.animationName,
			);
			if (kept) a.currentTime = kept[2];
		}
		return box;
	};
	const raise = () => {
		const box = place();
		if (!box) return;
		if (box.matches(":popover-open")) box.hidePopover();
		if (box.children.length) box.showPopover();
	};
	const dismiss = (notice) => {
		const focused = notice.contains(document.activeElement);
		notice.remove();
		raise();
		if (focused)
			top()
				?.querySelector("[autofocus], input, select, textarea, button")
				?.focus();
	};
	document.addEventListener("DOMContentLoaded", raise);
	// Called bare, so the event isn't taken for the host.
	document.addEventListener("htmx:before:swap", () => place());
	document.addEventListener("htmx:after:swap", raise);
	// A closed sheet takes their time with it: they leave as it starts to close.
	document.addEventListener(
		"beforetoggle",
		(e) => {
			const sheet = e.target;
			if (
				e.newState !== "closed" ||
				!(sheet instanceof HTMLDialogElement) ||
				!sheet.contains(document.getElementById("notices"))
			)
				return;
			const box = place(
				[...document.querySelectorAll("dialog:modal")]
					.filter((d) => d !== sheet)
					.pop() ?? document.body,
			);
			if (box.children.length) box.showPopover();
		},
		true,
	);
	document.addEventListener(
		"close",
		(e) => {
			if (e.target.contains(document.getElementById("notices"))) raise();
		},
		true,
	);
	document.addEventListener("animationend", (e) => {
		if (
			e.target.matches(".notice") &&
			(e.animationName === "notice-time" || e.animationName === "notice-wait")
		)
			dismiss(e.target);
	});
	document.addEventListener("click", (e) => {
		const close = e.target.closest(".notice-close");
		if (close) dismiss(close.closest(".notice"));
	});
}

// ---- Today: its self-refresh (#653, moved in #658) ----

// Today's refresh, marked data-refresh-when-idle, is cancelled unless the User is idle:
// no sheet open, no field outside one changed and no other request in flight. A
// response that was redirected, as to sign-in, is ignored.
{
	const userIdle = () =>
		!document.querySelector("dialog[open], .htmx-request:not([data-quiet])") &&
		![
			...document.querySelectorAll("main :is(input, textarea):not(dialog *)"),
		].some((e) =>
			e.type === "checkbox" || e.type === "radio"
				? e.checked !== e.defaultChecked
				: e.value !== e.defaultValue,
		);
	document.addEventListener("htmx:before:request", (e) => {
		if (e.target.matches("[data-refresh-when-idle]") && !userIdle())
			e.preventDefault();
	});
	document.addEventListener("htmx:before:response", (e) => {
		if (
			e.target.matches("[data-refresh-when-idle]") &&
			e.detail.ctx.response.raw.redirected
		)
			e.preventDefault();
	});
}
