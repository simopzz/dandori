package apptest

import (
	"net/url"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// FormData is what a form on a page submits, as a browser would.
type FormData struct {
	Action string
	Values url.Values
	// Button is the text its first submit button shows, and ButtonName its accessible
	// name: its aria-label, or else that text.
	Button, ButtonName string
}

// Get returns the first value of `field`.
func (f FormData) Get(field string) string { return f.Values.Get(field) }

// Form reads the form with the given `id` from `page`: its action and the values of its
// inputs, textareas and selects as they are shown.
func Form(t testing.TB, page, id string) FormData {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		t.Fatalf("parse page: %v", err)
	}
	var form *html.Node
	for n := range doc.Descendants() {
		if n.Type == html.ElementNode && n.Data == "form" && attr(n, "id") == id {
			form = n
			break
		}
	}
	if form == nil {
		var ids []string
		for n := range doc.Descendants() {
			if n.Type == html.ElementNode && n.Data == "form" {
				ids = append(ids, attr(n, "id"))
			}
		}
		t.Fatalf("page has no form with id %q; its forms have ids %q", id, ids)
	}
	return formData(form)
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
			if p.Type == html.ElementNode && slices.Contains(strings.Fields(attr(p, "class")), "notice") {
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
	return formData(form)
}

// HasNoticeAction reports whether a floating Notice of `page` offers a form, such
// as Undo.
func HasNoticeAction(t testing.TB, page string) bool {
	t.Helper()
	return noticeForm(t, page) != nil
}

// formData is what `form` submits, as a browser would.
func formData(form *html.Node) FormData {
	f := FormData{Action: attr(form, "action"), Values: url.Values{}}
	for n := range form.Descendants() {
		if n.Type == html.ElementNode && n.Data == "button" && attr(n, "type") != "button" && f.Button == "" {
			f.Button = shownText(n)
			f.ButtonName = f.Button
			if label := attr(n, "aria-label"); label != "" {
				f.ButtonName = label
			}
		}
		if n.Type != html.ElementNode || attr(n, "name") == "" || inTemplate(n, form) {
			continue
		}
		name := attr(n, "name")
		switch n.Data {
		case "input":
			switch attr(n, "type") {
			case "submit":
			case "radio", "checkbox":
				if hasAttr(n, "checked") {
					f.Values.Add(name, attr(n, "value"))
				}
			default:
				f.Values.Add(name, attr(n, "value"))
			}
		case "textarea":
			var b strings.Builder
			for c := range n.ChildNodes() {
				b.WriteString(c.Data)
			}
			// Browsers drop one newline right after <textarea>.
			f.Values.Add(name, strings.TrimPrefix(b.String(), "\n"))
		case "select":
			var first, selected string
			found, firstSet := false, false
			for o := range n.Descendants() {
				if o.Type != html.ElementNode || o.Data != "option" {
					continue
				}
				v := optionValue(o)
				if !firstSet {
					first, firstSet = v, true
				}
				if hasAttr(o, "selected") {
					selected, found = v, true
				}
			}
			if !found {
				selected = first
			}
			f.Values.Add(name, selected)
		}
	}
	return f
}

// inTemplate reports whether `n` is template content, which isn't submitted.
func inTemplate(n, form *html.Node) bool {
	for p := n.Parent; p != form; p = p.Parent {
		if p.Data == "template" {
			return true
		}
	}
	return false
}

func optionValue(o *html.Node) string {
	if hasAttr(o, "value") {
		return attr(o, "value")
	}
	var b strings.Builder
	for c := range o.ChildNodes() {
		b.WriteString(c.Data)
	}
	return strings.TrimSpace(b.String())
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func hasAttr(n *html.Node, key string) bool {
	for _, a := range n.Attr {
		if a.Key == key {
			return true
		}
	}
	return false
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
		if n.Type != html.ElementNode || n.Data != "label" || shownText(n) != label {
			continue
		}
		for c := range n.Descendants() {
			if c.Type == html.ElementNode && c.Data == "input" && attr(c, "type") == "radio" {
				f.Values.Set(attr(c, "name"), attr(c, "value"))
				return f
			}
		}
	}
	t.Fatalf("form %q has no radio button labelled %q", id, label)
	return f
}

// shownText is the text `n` shows, its whitespace collapsed.
func shownText(n *html.Node) string {
	var b strings.Builder
	for c := range n.Descendants() {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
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
		if n.Type == html.ElementNode && n.Data == "a" && strings.HasPrefix(attr(n, "href"), step) {
			return attr(n, "href"), attr(n, "hx-get")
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
		id, ok := strings.CutPrefix(attr(n, "id"), "ingredient-edit-")
		if n.Type != html.ElementNode || n.Data != "form" || !ok {
			continue
		}
		got := Form(t, page, attr(n, "id")).Get("name")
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
		if n.Type != html.ElementNode || n.Data != "a" || !strings.Contains(" "+attr(n, "class")+" ", " ingredient-line ") {
			continue
		}
		for c := range n.Descendants() {
			if c.Type == html.ElementNode && strings.Contains(" "+attr(c, "class")+" ", " line-name ") && c.FirstChild != nil {
				got := strings.TrimSpace(c.FirstChild.Data)
				if got == name {
					return attr(n, "href"), attr(n, "hx-get")
				}
				names = append(names, got)
				break
			}
		}
	}
	t.Fatalf("page lists no Ingredient named %q; it lists %q", name, names)
	return "", ""
}
