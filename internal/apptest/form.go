package apptest

import (
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"github.com/simopzz/dandori/internal/htmlpage"
)

// FormData is what a form on a page submits, as a browser would.
type FormData = htmlpage.Form

// Form reads the form with the given `id` from `page`: its action and the values of its
// inputs, textareas and selects as they are shown.
func Form(t testing.TB, page, id string) FormData {
	t.Helper()
	f, found, ids, err := htmlpage.FindForm(page, id)
	if err != nil {
		t.Fatalf("parse page: %v", err)
	}
	if !found {
		t.Fatalf("page has no form with id %q; its forms have ids %q", id, ids)
	}
	return f
}

// noticeForm is the form of the first floating Notice of `page` offering one, nil when
// none does.
func noticeForm(t testing.TB, page string) *html.Node {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		t.Fatalf("parse page: %v", err)
	}
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "form" {
			continue
		}
		for p := n.Parent; p != nil; p = p.Parent {
			if p.Type == html.ElementNode && slices.Contains(strings.Fields(htmlpage.Attr(p, "class")), "notice") {
				return n
			}
		}
	}
	return nil
}

// NoticeForm reads the form of the first floating Notice of `page` that offers one, such
// as Undo, as Form does.
func NoticeForm(t testing.TB, page string) FormData {
	t.Helper()
	form := noticeForm(t, page)
	if form == nil {
		t.Fatalf("no Notice of the page offers a form; its Notices say %q", Notices(t, page))
	}
	return htmlpage.ReadForm(form)
}

// HasNoticeAction reports whether a floating Notice of `page` offers a form, such
// as Undo.
func HasNoticeAction(t testing.TB, page string) bool {
	t.Helper()
	return noticeForm(t, page) != nil
}

// Choose reads the form with the given `id` from `page` as Form does, with the radio
// button labelled `label` checked in place of its group's.
func Choose(t testing.TB, page, id, label string) FormData {
	t.Helper()
	f := Form(t, page, id)
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		t.Fatalf("parse page: %v", err)
	}
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "label" || htmlpage.ShownText(n) != label {
			continue
		}
		for c := range n.Descendants() {
			if c.Type == html.ElementNode && c.Data == "input" && htmlpage.Attr(c, "type") == "radio" {
				f.Values.Set(htmlpage.Attr(c, "name"), htmlpage.Attr(c, "value"))
				return f
			}
		}
	}
	t.Fatalf("form %q has no radio button labelled %q", id, label)
	return f
}

// IngredientEditForm reads the form editing the Ingredient whose edit form holds the name
// `name`, as Form does: the Ingredient so named, or the one just refused with that
// name typed.
func IngredientEditForm(t testing.TB, page, name string) FormData {
	t.Helper()
	return Form(t, page, "ingredient-edit-"+editedIngredientID(t, page, name))
}

// IngredientDeleteLink is where the Delete of the Ingredient whose edit form holds the
// name `name` leads: `href`, the step asking before deleting it as a page, and `src`, the
// same step as the body of the sheet htmx opens.
func IngredientDeleteLink(t testing.TB, page, name string) (href, src string) {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		t.Fatalf("parse page: %v", err)
	}
	step := "/ingredients/" + editedIngredientID(t, page, name) + "/delete"
	for n := range doc.Descendants() {
		if n.Type == html.ElementNode && n.Data == "a" && strings.HasPrefix(htmlpage.Attr(n, "href"), step) {
			return htmlpage.Attr(n, "href"), htmlpage.Attr(n, "hx-get")
		}
	}
	t.Fatalf("page has no link to %s, the step deleting %q", step, name)
	return "", ""
}

// editedIngredientID is the id of the Ingredient whose edit form on `page` holds the
// name `name`.
func editedIngredientID(t testing.TB, page, name string) string {
	t.Helper()
	id, names := findIngredientEditForm(t, page, name)
	if id == "" {
		t.Fatalf("page has no edit form holding the name %q; its edit forms hold %q", name, names)
	}
	return id
}

// HasIngredientEditForm reports whether `page` has the edit form of an Ingredient holding
// the name `name`.
func HasIngredientEditForm(t testing.TB, page, name string) bool {
	t.Helper()
	id, _ := findIngredientEditForm(t, page, name)
	return id != ""
}

// findIngredientEditForm is the id of the Ingredient whose edit form on `page` holds the
// name `name`, or "", with the names its edit forms hold.
func findIngredientEditForm(t testing.TB, page, name string) (string, []string) {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		t.Fatalf("parse page: %v", err)
	}
	var names []string
	for n := range doc.Descendants() {
		id, ok := strings.CutPrefix(htmlpage.Attr(n, "id"), "ingredient-edit-")
		if n.Type != html.ElementNode || n.Data != "form" || !ok {
			continue
		}
		got := Form(t, page, htmlpage.Attr(n, "id")).Get("name")
		if got == name {
			return id, nil
		}
		names = append(names, got)
	}
	return "", names
}

// IngredientLink is where the line of the Ingredient named `name` in the Ingredients'
// list on `page` leads: its page, which holds its edit form.
func IngredientLink(t testing.TB, page, name string) string {
	t.Helper()
	href, _ := IngredientLinks(t, page, name)
	return href
}

// IngredientLinks are where the line of the Ingredient named `name` in the Ingredients'
// list on `page` leads: `href`, its page, and `src`, its sheet's body, which htmx loads.
func IngredientLinks(t testing.TB, page, name string) (href, src string) {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		t.Fatalf("parse page: %v", err)
	}
	var names []string
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "a" || !strings.Contains(" "+htmlpage.Attr(n, "class")+" ", " ingredient-line ") {
			continue
		}
		for c := range n.Descendants() {
			if c.Type == html.ElementNode && strings.Contains(" "+htmlpage.Attr(c, "class")+" ", " line-name ") && c.FirstChild != nil {
				got := strings.TrimSpace(c.FirstChild.Data)
				if got == name {
					return htmlpage.Attr(n, "href"), htmlpage.Attr(n, "hx-get")
				}
				names = append(names, got)
				break
			}
		}
	}
	t.Fatalf("page lists no Ingredient named %q; it lists %q", name, names)
	return "", ""
}
