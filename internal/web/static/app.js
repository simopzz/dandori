if ("serviceWorker" in navigator) navigator.serviceWorker.register("/sw.js");

// app.js loads blocking, before the body is parsed, and an element upgrades at its opening
// tag: whenParsed holds `start`, a read of the page or of an element's children, until
// they are parsed. A boosted swap inserts whole fragments, so it starts at once.
const whenParsed = (start, signal) => {
	if (document.readyState === "loading") {
		document.addEventListener("DOMContentLoaded", start, {
			once: true,
			signal,
		});
	} else {
		start();
	}
};

// ---- Sheets: the shared sheet components in web/components.templ ----

// A PanelSheet is a sheet too, but standing open from 1440px it neither tracks changes nor
// closes on close-sheet.
{
	const changeable = ".sheet:not(.panel-sheet)";
	const wide = () => matchMedia("(min-width: 1440px)").matches;
	const firstField = (s) =>
		s.querySelector(".sheet-body [autofocus]") ??
		s.querySelector(
			".sheet-body :is(input:not([type=hidden]), select, textarea):not(details:not([open]) *)",
		);

	// A sheet a page asks for with data-open opens as it loads, or as a boosted swap
	// brings it: a PanelSheet only below 1440px, any other with focus on its field in error.
	const opensAsked = (root) => {
		for (const s of root.querySelectorAll(".sheet[data-open]")) {
			if (s.open) continue;
			if (!s.matches(".panel-sheet")) {
				s.showModal();
				s.querySelector("[aria-invalid=true]")?.focus();
			} else if (!wide()) s.showModal();
		}
	};
	whenParsed(() => opensAsked(document));
	document.addEventListener("htmx:after:swap", (e) => {
		const target = e.detail.ctx.target;
		if (target instanceof Element) opensAsked(target);
	});

	// Once the User types or chooses in a sheet's form, a search aside, the veil no longer
	// closes it, until it closes or a form in it saves. It sets the attribute: setting
	// closedBy would add the property the veil's press checks.
	const changed = (s, is) => {
		s.changed = is;
		s.setAttribute("closedby", is ? "closerequest" : "any");
	};
	document.addEventListener("input", (e) => {
		const s = e.target.closest(changeable);
		if (s && !e.target.closest("[role=search]")) changed(s, true);
	});
	// close doesn't bubble: the capture sees it.
	document.addEventListener(
		"close",
		(e) => {
			if (e.target.matches?.(changeable)) changed(e.target, false);
		},
		true,
	);
	document.addEventListener("htmx:after:request", (e) => {
		const { request, response, hx } = e.detail.ctx;
		if (request.method === "POST" && response?.status < 400) {
			const s = e.target.closest?.(changeable);
			if (s) changed(s, false);
		}
		// A form marked data-closes-on-location closes its sheet once its answer is an HX-Location.
		if (e.target.matches?.("[data-closes-on-location]") && hx.location)
			e.target.closest(".sheet")?.close();
	});

	// A browser that doesn't know closedby closes a sheet on a press that starts and ends on
	// its veil, outside its box, so dragging out of a field doesn't close it.
	const onVeil = (e, s) => {
		const r = s.getBoundingClientRect();
		return (
			e.target === s &&
			(e.clientX < r.left ||
				e.clientX > r.right ||
				e.clientY < r.top ||
				e.clientY > r.bottom)
		);
	};
	document.addEventListener("pointerdown", (e) => {
		const s = e.target.closest(".sheet");
		if (s) s.veilPressed = !("closedBy" in s) && !s.changed && onVeil(e, s);
	});
	document.addEventListener("click", (e) => {
		const s = e.target.closest(".sheet");
		if (s?.veilPressed && onVeil(e, s)) s.close();
	});

	// close-sheet, which an answer triggers with HX-Trigger (web.CloseSheet), closes the
	// sheet the form is in, not one open beneath it.
	document.addEventListener("close-sheet", (e) => {
		e.stopPropagation();
		e.target.closest?.(changeable)?.close();
	});

	// A button marked data-closes-dialog closes the dialog it is in.
	document.addEventListener("click", (e) =>
		e.target.closest("[data-closes-dialog]")?.closest("dialog")?.close(),
	);

	// A sheet link (data-sheet) opens its sheet over its own. To a sheet open beneath its
	// own, it closes its own, going back; once the form there has changed, without asking
	// for the body again, so what was typed is kept.
	document.addEventListener("htmx:before:request", (e) => {
		const link = e.target.closest?.("[data-sheet]");
		if (!link) return;
		const s = document.getElementById(link.dataset.sheet);
		if (s.open && s.changed && !s.contains(link)) {
			e.preventDefault();
			link.closest("dialog")?.close();
		}
	});

	// After a swap a sheet link opens its sheet at its first field, a data-panel-sheet link
	// its PanelSheet below 1440px. A swap into a whole SheetBody or SectionBody focuses its
	// field in error (a SheetBody's autofocus failing that); one into a part leaves the focus.
	document.addEventListener("htmx:after:swap", (e) => {
		const target = e.detail.ctx.target;
		const link = e.target.closest?.("[data-sheet]");
		if (link) {
			const s = document.getElementById(link.dataset.sheet);
			if (!s.open) s.showModal();
			else if (!s.contains(link)) link.closest("dialog")?.close();
			firstField(s)?.focus();
		}
		const panel = e.target.closest?.("[data-panel-sheet]");
		if (panel) {
			const s = document.getElementById(panel.dataset.panelSheet);
			if (!s.open && !wide()) s.showModal();
		}
		const body = e.target.closest?.("[data-sheet-body]");
		if (body && body === target) {
			const s = body.closest(".sheet");
			if (!s.open) s.showModal();
			(
				body.querySelector("[aria-invalid=true]") ??
				body.querySelector("[autofocus]")
			)?.focus();
		}
		const section = e.target.closest?.("[data-section-body]");
		if (section && section === target)
			section.querySelector("[aria-invalid=true]")?.focus();
	});

	// The AddButton's menu of choices closes on a choice and leaves focus on the button it chose,
	// which sits in the fab-group at the same place as its option in the menu.
	document.addEventListener("change", (e) => {
		const menu = e.target.closest(".fab-menu");
		if (!menu) return;
		menu.hidePopover();
		menu.previousElementSibling.children[
			[...menu.children].indexOf(e.target.closest("label"))
		].focus();
	});
}

// ---- Forms: a select that disables a field ----

// A select marked data-disables disables and unchecks the field it names in its form
// unless it chooses data-unless. The capture runs it before anything reads the form.
document.addEventListener(
	"change",
	(e) => {
		const { disables, unless } = e.target.dataset ?? {};
		const field = disables && e.target.form?.elements[disables];
		if (!field) return;
		field.disabled = e.target.value !== unless;
		if (field.disabled) field.checked = false;
	},
	true,
);

// ---- Layout: the busy button, the page's lang and the Notices ----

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

// A phone's keyboard covers the foot of a sheet without resizing the page, so app.css lifts
// the Notices there by its height. Zoomed in, the visual viewport is smaller for another
// reason.
{
	const viewport = window.visualViewport;
	const measure = () => {
		const covered =
			viewport.scale > 1
				? 0
				: window.innerHeight - viewport.height - viewport.offsetTop;
		document.documentElement.style.setProperty(
			"--keyboard-height",
			`${Math.max(0, covered)}px`,
		);
	};
	viewport.addEventListener("resize", measure);
	viewport.addEventListener("scroll", measure);
}

// Each Notice goes when its time (its animation in app.css) runs out or its Close is
// pressed. An open sheet makes the page inert, so they move into the top one, keeping their
// time, and do so before a swap adds one, so a screen reader hears it in a live region.
{
	const lastModal = (but) =>
		[...document.querySelectorAll("dialog:modal")]
			.filter((d) => d !== but)
			.pop();
	const top = () =>
		document.activeElement?.closest("dialog:modal") ?? lastModal();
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
		// A sheet keeps this much room for those it holds (app.css).
		document.documentElement.style.setProperty(
			"--notices-height",
			`${box.offsetHeight}px`,
		);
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
			const box = place(lastModal(sheet) ?? document.body);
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
