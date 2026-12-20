package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestJSONNavigationAndEdit(t *testing.T) {
	a := testApp(t)
	value := ui.NewSignal("{\"a\":{\"b\":1},\"list\":[{\"tag\":\"x\"},{\"tag\":\"y\"}]}")
	view := ui.NewTester(func() { a.jsonTree("t", value, true, 400) }, 700, 400)
	view.Frame()
	if !view.HasText("list") {
		t.Fatalf("root keys: %v", view.Texts())
	}
	click(t, view, "list")
	view.Frame()
	view.Frame()
	if !view.HasText("[0] x") || !view.HasText("[1] y") {
		t.Fatalf("list items: %v", view.Texts())
	}
	click(t, view, "[0] x")
	view.Frame()
	view.Frame()
	if !view.HasText("list") {
		t.Fatalf("breadcrumb: %v", view.Texts())
	}
	click(t, view, "根")
	view.Frame()
	view.Frame()
	if !view.HasText("a") {
		t.Fatalf("root nav missing: %v", view.Texts())
	}
	click(t, view, "a")
	view.Frame()
	a.jsonNavs["t"].ed.Buffer.Set("{\"b\":2}")
	view.Frame()
	view.Frame()
	if !strings.Contains(value.Peek(), "\"b\": 2") {
		t.Fatalf("edit not written back: %s", value.Peek())
	}
}
