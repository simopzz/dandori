// d-demo-guide keeps the demo's guide in view and in step with the page: it moves into the
// top open sheet, which makes the rest of the page inert, says its words for the element on
// screen there, and keeps in a cookie whether it is folded, for the server to render it so.
customElements.define(
	"d-demo-guide",
	class extends HTMLElement {
		connectedCallback() {
			this.stop = new AbortController();
			const { signal } = this.stop;
			this.resized = new ResizeObserver(() => this.measure());
			this.resized.observe(this);
			// Not on toggle, which comes late enough for a page opened at once to miss the fold.
			this.folds = new MutationObserver(([{ target }]) => {
				// biome-ignore lint/suspicious/noDocumentCookie: the Cookie Store API isn't in every browser.
				document.cookie = `${this.dataset.foldCookie}; path=/; samesite=lax; max-age=${target.open ? 0 : 86400}`;
				this.says = null;
				this.follow();
			});
			whenParsed(() => {
				this.folds.observe(this.querySelector("details"), {
					attributeFilter: ["open"],
				});
				this.follow();
			}, signal);

			const follow = () => this.follow();
			document.addEventListener(
				"htmx:after:swap",
				(e) => {
					// htmx scrolls a page it opened to its top, after the guide connected.
					if (e.detail.ctx.target === document.body) this.says = null;
					this.follow();
				},
				{ signal },
			);
			addEventListener("resize", follow, { signal });
			// A dialog's toggle and close don't bubble.
			const capture = { capture: true, signal };
			document.addEventListener("close", follow, capture);
			// A closed sheet hides what it holds: the guide leaves as it starts to close.
			document.addEventListener(
				"beforetoggle",
				(e) => {
					if (e.newState === "closed" && e.target === this.parentElement)
						this.follow(e.target);
				},
				capture,
			);
			document.addEventListener("toggle", follow, capture);
			this.addEventListener(
				"click",
				(e) => {
					if (!e.target.closest("[data-folds-guide]")) return;
					this.querySelector("details").open = false;
					this.querySelector("summary").focus();
				},
				{ signal },
			);
		}

		measure() {
			document.documentElement.style.setProperty(
				"--guide-height",
				`${this.offsetHeight}px`,
			);
		}

		follow(closing) {
			const top =
				[...document.querySelectorAll("dialog:modal")]
					.filter((sheet) => sheet !== closing)
					.pop() ?? document.body;
			// Moving it connects it again, which follows again.
			if (this.parentElement !== top) {
				this.popover = null;
				top.append(this);
				return;
			}
			// In the top layer, a sheet sliding open doesn't carry it along.
			if (top !== document.body && !this.matches(":popover-open")) {
				this.popover = "manual";
				this.showPopover();
			}
			const all = [...this.querySelectorAll(".guide-words")];
			const marked = (mark) =>
				[...top.querySelectorAll(`[data-guide="${mark}"]`)].find((el) =>
					el.checkVisibility(),
				);
			const says =
				all.findLast(
					({ dataset }) =>
						marked(dataset.for) && (!dataset.beside || marked(dataset.beside)),
				) ?? all[0];
			for (const words of all) words.hidden = words !== says;
			if (this.says === says) return;
			this.says = says;
			this.measure();
			if (this.querySelector("details").open)
				marked(says.dataset.for)?.scrollIntoView({
					block: "nearest",
					inline: "nearest",
				});
		}

		disconnectedCallback() {
			this.stop.abort();
			this.resized.disconnect();
			this.folds.disconnect();
			document.documentElement.style.removeProperty("--guide-height");
		}
	},
);
