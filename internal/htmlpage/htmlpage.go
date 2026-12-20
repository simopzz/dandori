// Package htmlpage reads a page the app served as a browser without JavaScript does: the
// values a form submits, where a link leads and what a sheet holds. Tests read pages with
// it, and so does the dev seed, which drives the app's own forms.
package htmlpage

import (
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

type Form struct {
	Action string
	Values url.Values
	// ButtonName is its first submit button's accessible name: its aria-label, or else
	// its text.
	Button, ButtonName string
}

func (f Form) Get(field string) string { return f.Values.Get(field) }

// FindForm's `ids` are the ids of the forms `page` has, when none is `id`.
func FindForm(page, id string) (f Form, found bool, ids []string, err error) {
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return Form{}, false, nil, err
	}
	for n := range doc.Descendants() {
		if n.Type == html.ElementNode && n.Data == "form" {
			if Attr(n, "id") == id {
				return ReadForm(n), true, nil, nil
			}
			ids = append(ids, Attr(n, "id"))
		}
	}
	return Form{}, false, ids, nil
}

// FindLink reads `page` without JavaScript, so a link in a noscript counts too.
func FindLink(page, text string) (href string, found bool, err error) {
	doc, err := html.ParseWithOptions(strings.NewReader(page), html.ParseOptionEnableScripting(false))
	if err != nil {
		return "", false, err
	}
	for n := range doc.Descendants() {
		if n.Type == html.ElementNode && n.Data == "a" && strings.Contains(ShownText(n), text) {
			return Attr(n, "href"), true, nil
		}
	}
	return "", false, nil
}

func FindHrefs(page, prefix string) ([]string, error) {
	doc, err := html.ParseWithOptions(strings.NewReader(page), html.ParseOptionEnableScripting(false))
	if err != nil {
		return nil, err
	}
	var hrefs []string
	for n := range doc.Descendants() {
		if href := Attr(n, "href"); n.Type == html.ElementNode && n.Data == "a" && strings.HasPrefix(href, prefix) {
			hrefs = append(hrefs, href)
		}
	}
	return hrefs, nil
}

// FindSheetText reads the sheet `page` holds that the button saying `button` opens,
// whether open or closed.
func FindSheetText(page, button string) (text string, found bool, err error) {
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return "", false, err
	}
	var id string
	for n := range doc.Descendants() {
		if n.Type == html.ElementNode && n.Data == "button" && Attr(n, "command") == "show-modal" && ShownText(n) == button {
			id = Attr(n, "commandfor")
			break
		}
	}
	for n := range doc.Descendants() {
		if id != "" && n.Type == html.ElementNode && n.Data == "dialog" && Attr(n, "id") == id {
			return ShownText(n), true, nil
		}
	}
	return "", false, nil
}

func ReadForm(form *html.Node) Form {
	f := Form{Action: Attr(form, "action"), Values: url.Values{}}
	for n := range form.Descendants() {
		if n.Type == html.ElementNode && n.Data == "button" && Attr(n, "type") != "button" && f.Button == "" {
			f.Button = ShownText(n)
			f.ButtonName = f.Button
			if label := Attr(n, "aria-label"); label != "" {
				f.ButtonName = label
			}
		}
		if n.Type != html.ElementNode || Attr(n, "name") == "" || inTemplate(n, form) {
			continue
		}
		name := Attr(n, "name")
		switch n.Data {
		case "input":
			switch Attr(n, "type") {
			case "submit":
			case "radio", "checkbox":
				if HasAttr(n, "checked") {
					f.Values.Add(name, Attr(n, "value"))
				}
			default:
				f.Values.Add(name, Attr(n, "value"))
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
				if HasAttr(o, "selected") {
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

func inTemplate(n, form *html.Node) bool {
	for p := n.Parent; p != form; p = p.Parent {
		if p.Data == "template" {
			return true
		}
	}
	return false
}

func optionValue(o *html.Node) string {
	if HasAttr(o, "value") {
		return Attr(o, "value")
	}
	var b strings.Builder
	for c := range o.ChildNodes() {
		b.WriteString(c.Data)
	}
	return strings.TrimSpace(b.String())
}

// Attr is "" when `n` has none.
func Attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func HasAttr(n *html.Node, key string) bool {
	for _, a := range n.Attr {
		if a.Key == key {
			return true
		}
	}
	return false
}

// ShownText collapses whitespace.
func ShownText(n *html.Node) string {
	var b strings.Builder
	for c := range n.Descendants() {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}
