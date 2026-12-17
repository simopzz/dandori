if ("serviceWorker" in navigator) navigator.serviceWorker.register("/sw.js");

// app.js loads blocking, so on a full page load it runs before the body is parsed, and an
// element upgrades at its opening tag, before its children: whenParsed holds `start`, a
// read of the page or of an element's children, until they are. A boosted swap inserts
// whole fragments, so it starts at once.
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

// ---- The Plan grid -------------------------------------------------------------------

// d-plan-grid is the grid's scrolling box. It widens the days so a whole number of them
// fills the box after the Slot column, starts scrolled to the chosen day or else today,
// and works the bar before it, which counts the days out of view on each side and slides
// a page of them. It reads the days each time, as choosing one morphs them.
customElements.define(
	"d-plan-grid",
	class extends HTMLElement {
		connectedCallback() {
			this.stop = new AbortController();
			whenParsed(() => this.start(), this.stop.signal);
		}

		start() {
			const { signal } = this.stop;
			const bar = this.previousElementSibling;
			const [earlier, more] = bar.children;
			const corner = () => this.querySelector(".grid-corner");

			const fit = () => {
				this.style.removeProperty("--day-column");
				const day = this.querySelector("thead .grid-day");
				if (
					!day ||
					this.querySelector("table").offsetWidth <= this.clientWidth + 1
				)
					return;
				const room = this.clientWidth - corner().offsetWidth;
				const shown = Math.max(1, Math.floor(room / day.offsetWidth));
				this.style.setProperty("--day-column", `${room / shown}px`);
			};

			const today =
				this.querySelector("thead .grid-chosen") ??
				this.querySelector("thead .grid-today");
			const toToday = () => {
				const sticky = corner().getBoundingClientRect().right;
				// To, not by: snapping takes a scroll by even a fraction to the next day.
				if (today && this.scrollWidth > this.clientWidth) {
					this.scrollTo({
						left: this.scrollLeft + today.getBoundingClientRect().left - sticky,
						behavior: "instant",
					});
				}
			};

			// A day cut at an edge counts as out of view.
			const read = () => {
				const days = [...this.querySelectorAll("thead .grid-day")].map((th) =>
					th.getBoundingClientRect(),
				);
				const start = corner().getBoundingClientRect().right;
				const end =
					this.getBoundingClientRect().left +
					this.clientLeft +
					this.clientWidth;
				return {
					days,
					start,
					room: end - start,
					before: days.filter((d) => d.left < start - 1),
					after: days.filter((d) => d.right > end + 1),
				};
			};
			const say = (button, n) => {
				if (!n && button === document.activeElement)
					this.focus({ preventScroll: true });
				button.style.visibility = n ? "" : "hidden";
				button.querySelector("span").textContent = (
					n === 1 ? button.dataset.one : button.dataset.many
				).replace("%d", n);
			};
			const count = () => {
				const { days, room, before, after } = read();
				bar.hidden =
					!days.length || days.at(-1).right - days[0].left <= room + 1;
				say(earlier, before.length);
				say(more, after.length);
			};
			const slideTo = (day, start) =>
				day && this.scrollBy({ left: day.left - start });
			earlier.addEventListener(
				"click",
				() => {
					const { days, start, room, before } = read();
					const last = before.at(-1);
					slideTo(
						last && (days.find((d) => last.right - d.left <= room + 1) ?? last),
						start,
					);
				},
				{ signal },
			);
			more.addEventListener(
				"click",
				() => {
					const { start, after } = read();
					slideTo(after[0], start);
				},
				{ signal },
			);

			fit();
			toToday();
			addEventListener("load", toToday, { once: true, signal });
			this.addEventListener("scroll", count, { passive: true, signal });
			this.resized = new ResizeObserver(() => {
				fit();
				count();
			});
			this.resized.observe(this);
			count();
		}

		disconnectedCallback() {
			this.stop.abort();
			this.resized?.disconnect();
		}
	},
);

// d-show-repeats keeps the legend's show-repeats choice in this browser, and sets its
// checkbox as the legend loads, a swap included: the choice is the User's own, of how
// the grid looks.
customElements.define(
	"d-show-repeats",
	class extends HTMLElement {
		connectedCallback() {
			this.stop = new AbortController();
			whenParsed(() => {
				const box = this.querySelector("input");
				box.checked = localStorage.getItem("dandori.show-repeats") !== "no";
				box.onchange = () =>
					localStorage.setItem(
						"dandori.show-repeats",
						box.checked ? "yes" : "no",
					);
			}, this.stop.signal);
		}

		disconnectedCallback() {
			this.stop.abort();
		}
	},
);

// ---- end of the Plan grid ------------------------------------------------------------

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
			this.stop = new AbortController();
			whenParsed(() => this.start(), this.stop.signal);
		}

		start() {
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
			this.stop.abort();
			clearInterval(this.timer);
			this.log?.removeEventListener(this.dataset.event, this.onPhase);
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
