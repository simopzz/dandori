// d-demo-guide keeps the demo's guide in view and in step with the page: it moves into the
// top open sheet, which makes the rest of the page inert, says its words for the element on
// screen there, and keeps in cookies its step and whether it is folded, for the server to
// render it so.
//
// The step comes from the elements the page marks. The Cycle's page tells how the kitchen
// stands; any other may say nothing of it, which leaves the step as it was.
{
	const stepFrom = (step) => {
		const has = (...marks) =>
			marks.some((mark) => document.querySelector(`[data-guide="${mark}"]`));
		if (has("friday")) return "out";
		if (step === "out" && !has("friday-out")) return step;
		if (has("run", "progress")) return "watch";
		if (has("proposal", "approve")) return "decide";
		// Rejected, a Plan Proposal leaves the changes awaiting another: the story is over.
		if (has("plan-around", "next-first")) return step === "done" ? step : "ask";
		return has("friday-out") ? "done" : step;
	};

	const keep = (cookie, seconds) => {
		// biome-ignore lint/suspicious/noDocumentCookie: the Cookie Store API isn't in every browser.
		document.cookie = `${cookie}; path=/; samesite=lax; max-age=${seconds}`;
	};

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
					keep(this.dataset.foldCookie, target.open ? 0 : 86400);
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
				// Nothing on the page that follows tells a rejection from a Plan never asked for.
				document.addEventListener(
					"submit",
					(e) => {
						if (e.target.querySelector('[data-guide="send-back"]'))
							this.keepStep("done");
					},
					capture,
				);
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

			keepStep(step) {
				keep(`${this.dataset.stepCookie}=${step}`, 86400);
			}

			moveOn() {
				const step = stepFrom(this.dataset.step);
				if (step === this.dataset.step) return;
				this.dataset.step = step;
				this.keepStep(step);
				const items = [...this.querySelectorAll(".guide-steps li")];
				const at = items.findIndex((li) => li.dataset.at === step);
				for (const [i, li] of items.entries()) {
					li.classList.toggle("guide-done", at < 0 || i < at);
					li.classList.toggle("guide-now", i === at);
					if (i === at) li.setAttribute("aria-current", "step");
					else li.removeAttribute("aria-current");
				}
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
				this.moveOn();
				const all = [...this.querySelectorAll(".guide-words")];
				const now = all.filter(
					({ dataset }) => dataset.at === this.dataset.step,
				);
				const marked = (mark) =>
					[...top.querySelectorAll(`[data-guide="${mark}"]`)].find((el) =>
						el.checkVisibility(),
					);
				const says =
					now.findLast(
						({ dataset }) =>
							marked(dataset.for) &&
							(!dataset.beside || marked(dataset.beside)),
					) ?? now[0];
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
}
