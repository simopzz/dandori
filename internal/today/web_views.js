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
		if (e.target.matches?.("[data-refresh-when-idle]") && !userIdle())
			e.preventDefault();
	});
	document.addEventListener("htmx:before:response", (e) => {
		if (
			e.target.matches?.("[data-refresh-when-idle]") &&
			e.detail.ctx.response.raw.redirected
		)
			e.preventDefault();
	});
}
