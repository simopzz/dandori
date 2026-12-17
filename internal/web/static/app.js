if ("serviceWorker" in navigator) navigator.serviceWorker.register("/sw.js");

// Sheets: the shared sheet components in web/components.templ. A PanelSheet is a sheet
// too, but standing open from 1440px it neither tracks changes nor closes on close-sheet.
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
	opensAsked(document);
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
	document.addEventListener("close-sheet", (e) =>
		e.target.closest?.(changeable)?.close(),
	);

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

	// After a swap, in the order the event bubbles: a sheet link opens its sheet and focuses
	// its autofocus field or its first; a link marked data-panel-sheet opens its PanelSheet,
	// below 1440px only. A swap into a SheetBody, as the target, opens its sheet and focuses
	// the field in error, or else autofocus; a swap into a part of it leaves the focus. A
	// SectionBody focuses the field in error alone.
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

	// The AddButton's menu of choices closes on a choice and leaves focus on the + it made,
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

// The Ingredients: ingredients/web_views.templ.
{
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

	// A list marked data-keeps-focus, listed again, keeps the focus on the line holding it,
	// the one whose sheet just closed on a save handed it back, or hands it to the search it
	// names when that line no longer matches. A swap a line starts, opening its sheet,
	// bubbles here too, and isn't the list's.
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

// The Run's live line (#661): counts in the browser from each phase event's seconds, so it
// ticks on whatever clock the server runs, and says so plainly after 30 s without a word.
customElements.define(
	"d-run-live",
	class extends HTMLElement {
		connectedCallback() {
			this.log = this.closest(".conversation").querySelector(
				".conversation-lines",
			);
			[this.lead, this.rest] = this.querySelector(
				".conversation-live-text",
			).children;
			this.onPhase = (e) => {
				const now = Date.now();
				const next = JSON.parse(e.detail.data);
				// In one phase the earlier start wins: a clock standing still says 0.
				this.phaseAt = Math.min(
					next.kind === this.phase?.kind
						? this.phaseAt
						: Number.POSITIVE_INFINITY,
					now - next.for * 1000,
				);
				this.phase = next;
				this.heardAt = next.heard == null ? null : now - next.heard * 1000;
				this.show();
			};
			this.log.addEventListener(this.dataset.event, this.onPhase);
			this.timer = setInterval(() => this.show(), 1000);
		}

		disconnectedCallback() {
			clearInterval(this.timer);
			this.log.removeEventListener(this.dataset.event, this.onPhase);
		}

		show() {
			if (!this.phase) return;
			const clock = (ms) => {
				const s = Math.max(0, Math.floor(ms / 1000));
				return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
			};
			const ago = (ms) =>
				ms < 60000 ? `${Math.max(0, Math.floor(ms / 1000))} s` : clock(ms);
			const now = Date.now();
			const quiet = this.phase.asked ? now - (this.heardAt ?? this.phaseAt) : 0;
			this.lead.textContent = `${this.dataset.working} · ${this.phase.line} · ${clock(now - this.phaseAt)}`;
			if (!this.phase.asked) this.rest.textContent = "";
			else if (quiet >= 30000)
				this.rest.textContent = `. ${this.dataset.silent.replace("%s", ago(quiet))}`;
			else
				this.rest.textContent = `, ${this.heardAt == null ? this.dataset.noWord : this.dataset.lastWord.replace("%s", ago(quiet))}`;
			this.toggleAttribute("data-quiet", quiet >= 30000);
		}
	},
);
