package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParseClashFragment(t *testing.T) {
	sn := Snippet{Name: "sub", Source: SourceRemote}
	body := "proxies:\n" +
		"  - {name: 香港 01, type: ss, server: a.test, port: 8388, cipher: aes-128-gcm, password: p, udp: true}\n" +
		"  - {name: skip, type: snell, server: b.test, port: 1, psk: x}\n" +
		"proxy-groups:\n" +
		"  - {name: auto, type: url-test, proxies: [香港 01]}\n"
	f, e := ParseFragment(sn, body)
	if e != nil {
		t.Fatal(e)
	}
	outbounds := arr(f.Singbox["outbounds"])
	if len(outbounds) != 1 || len(f.Warnings) != 1 {
		t.Fatalf("%s", Pretty(f))
	}
	o := obj(outbounds[0])
	if o["tag"] != "香港 01" || o["type"] != "shadowsocks" || o["method"] != "aes-128-gcm" || o["server_port"] != 8388 {
		t.Fatalf("%s", Pretty(o))
	}
	if _, ok := o["name"]; ok {
		t.Fatal("name kept")
	}
	if f.Clash == nil || len(arr(f.Clash["proxy-groups"])) != 1 {
		t.Fatal("clash document not exposed")
	}
}

func TestParseSingboxFragmentNormalizesTags(t *testing.T) {
	f, e := ParseFragment(Snippet{Name: "sub", Source: SourceRemote}, "{\"outbounds\":[{\"type\":\"direct\",\"name\":\"DIRECT\"}],\"dns\":{\"final\":\"x\"}}")
	if e != nil {
		t.Fatal(e)
	}
	o := obj(arr(f.Singbox["outbounds"])[0])
	if o["tag"] != "DIRECT" {
		t.Fatalf("%s", Pretty(o))
	}
	if f.Clash != nil {
		t.Fatal("singbox fragment exposed as clash")
	}
	if obj(f.Singbox["dns"])["final"] != "x" {
		t.Fatal("other sections dropped")
	}
}

func TestParseDetectsLinks(t *testing.T) {
	body := "vless://11111111-2222-3333-4444-555555555555@a.test:443?security=tls&type=ws&path=%2Fws#东京"
	f, e := ParseFragment(Snippet{Name: "sub", Source: SourceRemote}, body)
	if e != nil {
		t.Fatal(e)
	}
	if f.Format != "links" || len(arr(f.Singbox["outbounds"])) != 1 {
		t.Fatalf("%s", Pretty(f))
	}
	if str(obj(arr(f.Singbox["outbounds"])[0])["tag"]) != "东京" {
		t.Fatalf("%s", Pretty(f.Singbox))
	}
}

func TestParseDetectsClashJSON(t *testing.T) {
	body := "{\"proxies\":[{\"name\":\"a\",\"type\":\"ss\",\"server\":\"a.test\",\"port\":1,\"cipher\":\"aes-128-gcm\",\"password\":\"p\"}]}"
	f, e := ParseFragment(Snippet{Name: "sub", Source: SourceRemote}, body)
	if e != nil {
		t.Fatal(e)
	}
	if f.Format != "clash" || len(arr(f.Singbox["outbounds"])) != 1 {
		t.Fatalf("%s", Pretty(f))
	}
}

func TestComposeNamespacesRemoteSnippets(t *testing.T) {
	base := Fragment{Name: "base", Source: SourceLocal, Singbox: Object{
		"outbounds": []any{
			Object{"type": "direct", "tag": "direct"},
			Object{"type": "block", "tag": "block"},
			Object{"type": "selector", "tag": "PROXY", "outbounds": []any{}},
		},
		"route": Object{"final": "direct", "rules": []any{Object{"action": "route", "outbound": "PROXY"}}},
	}}
	remote := Fragment{Name: "sub", Source: SourceRemote, Singbox: Object{
		"outbounds": []any{Object{"type": "vless", "tag": "hk"}},
		"route":     Object{"final": "hk", "rules": []any{Object{"action": "route", "outbound": "hk"}}},
	}}
	other := Fragment{Name: "sub2", Source: SourceRemote, Singbox: Object{
		"outbounds": []any{Object{"type": "vless", "tag": "jp"}},
	}}
	config, warnings, e := Compose([]Fragment{base, remote, other})
	if e != nil {
		t.Fatal(e)
	}
	out := arr(config["outbounds"])
	tags := []string{}
	for _, v := range out {
		tags = append(tags, str(obj(v)["tag"]))
	}
	if strings.Join(tags, ",") != "direct,block,PROXY,sub:hk,sub2:jp,sub,sub2" {
		t.Fatalf("%v", tags)
	}
	proxy := obj(out[2])
	if strings.Join(toStrings(arr(proxy["outbounds"])), ",") != "sub,sub2" {
		t.Fatalf("PROXY members %v", proxy["outbounds"])
	}
	if str(obj(config["route"])["final"]) != "sub:hk" {
		t.Fatalf("final %v", obj(config["route"])["final"])
	}
	rules := arr(obj(config["route"])["rules"])
	if str(obj(rules[0])["outbound"]) != "PROXY" {
		t.Fatal("local rule was rewritten")
	}
	if str(obj(rules[1])["outbound"]) != "sub:hk" {
		t.Fatal("remote rule not namespaced")
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "route.final") {
		t.Fatalf("%v", warnings)
	}
}

func TestComposeSingleFragmentKeepsTags(t *testing.T) {
	f := Fragment{Name: "sub", Source: SourceRemote, Singbox: Object{
		"outbounds": []any{Object{"type": "vless", "tag": "hk"}},
		"route":     Object{"rules": []any{Object{"action": "route", "outbound": "hk"}}},
	}}
	config, _, e := Compose([]Fragment{f})
	if e != nil {
		t.Fatal(e)
	}
	out := arr(config["outbounds"])
	if str(obj(out[0])["tag"]) != "hk" || str(obj(out[1])["tag"]) != "PROXY" {
		t.Fatalf("%s", Pretty(out))
	}
	if str(obj(arr(obj(config["route"])["rules"])[0])["outbound"]) != "hk" {
		t.Fatal("reference renamed")
	}
}

func TestComposeDedupesLastTag(t *testing.T) {
	a := Fragment{Name: "a", Source: SourceLocal, Singbox: Object{"outbounds": []any{Object{"type": "direct", "tag": "x", "note": "first"}}}}
	b := Fragment{Name: "b", Source: SourceLocal, Singbox: Object{"outbounds": []any{Object{"type": "direct", "tag": "x", "note": "second"}}}}
	config, _, e := Compose([]Fragment{a, b})
	if e != nil {
		t.Fatal(e)
	}
	count, note := 0, ""
	for _, v := range arr(config["outbounds"]) {
		if str(obj(v)["tag"]) == "x" {
			count++
			note = str(obj(v)["note"])
		}
	}
	if count != 1 || note != "second" {
		t.Fatalf("%s", Pretty(config["outbounds"]))
	}
}

func toStrings(items []any) []string {
	out := []string{}
	for _, v := range items {
		out = append(out, str(v))
	}
	return out
}

func TestSnippetHookReadsClash(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("proxies:\n" +
			"  - {name: a, type: ss, server: a.test, port: 1, cipher: aes-128-gcm, password: p}\n" +
			"  - {name: b, type: ss, server: b.test, port: 2, cipher: aes-128-gcm, password: p}\n"))
	}))
	defer srv.Close()
	hook := "export function onSnippet({singbox, clash}) {\n" +
		"  return {outbounds: [{type: \"direct\", tag: \"nodes-\" + clash.proxies.length}]};\n" +
		"}"
	sn := Snippet{ID: "s", Name: "sub", Source: SourceRemote, URL: srv.URL, Hook: &hook}
	f, e := (Service{}).Resolve(context.Background(), sn, true)
	if e != nil {
		t.Fatal(e)
	}
	if str(obj(arr(f.Singbox["outbounds"])[0])["tag"]) != "nodes-2" {
		t.Fatalf("%s", Pretty(f.Singbox))
	}
}

func TestSnippetHookClashAbsentForSingbox(t *testing.T) {
	hook := "export function onSnippet(input) {\n" +
		"  return {outbounds: [{type: \"direct\", tag: \"clash:\" + (\"clash\" in input)}]};\n" +
		"}"
	sn := Snippet{ID: "s", Name: "sub", Source: SourceLocal, Content: "{\"outbounds\":[]}", Hook: &hook}
	f, e := (Service{}).Resolve(context.Background(), sn, true)
	if e != nil {
		t.Fatal(e)
	}
	if str(obj(arr(f.Singbox["outbounds"])[0])["tag"]) != "clash:false" {
		t.Fatalf("%s", Pretty(f.Singbox))
	}
}

func TestHooks(t *testing.T) {
	input := Object{"singbox": Object{"outbounds": []any{}}}
	ok := "export function onGenerate({singbox}) { singbox.test = true; return singbox; }"
	if _, e := RunHook(context.Background(), ok, "onGenerate", Clone(input)); e != nil {
		t.Fatal(e)
	}
	for _, source := range []string{
		"export function other() { return {}; }",
		"export function onGenerate() { throw new Error(\"failure\"); }",
		"export function onGenerate() { return null; }",
		"export function onGenerate() { return []; }",
		"export function onGenerate() { return undefined; }",
	} {
		if _, e := RunHook(context.Background(), source, "onGenerate", Clone(input)); e == nil {
			t.Fatalf("source accepted: %s", source)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, e := RunHook(ctx, "export function onGenerate() { for (;;) {} }", "onGenerate", input); e == nil {
		t.Fatal("hook did not cancel")
	}
}

func TestHookInputShapes(t *testing.T) {
	c := Config{Snippets: []Snippet{{ID: "s", Key: "sub", Name: "sub", Source: SourceLocal, Content: `{"outbounds":[]}`}}, Profiles: []Profile{{ID: "p", Name: "Main", Snippets: []string{"s"}}}}
	svc := Service{}
	in, e := svc.SnippetHookInput(context.Background(), c.Snippets[0], false)
	if e != nil {
		t.Fatal(e)
	}
	if obj(in["snippet"])["name"] != "sub" || obj(in["snippet"])["key"] != "sub" || in["singbox"] == nil {
		t.Fatalf("%s", Pretty(in))
	}
	pin, e := svc.ProfileHookInput(context.Background(), c, c.Profiles[0], false)
	if e != nil {
		t.Fatal(e)
	}
	part := obj(obj(pin["snippets"])["sub"])
	if pin["singbox"] == nil || part == nil || part["singbox"] == nil {
		t.Fatalf("%s", Pretty(pin))
	}
}

func TestHookLogCapture(t *testing.T) {
	lines := []string{}
	ctx := WithHookLog(context.Background(), func(line string) { lines = append(lines, line) })
	if _, e := RunHook(ctx, `export function onGenerate({singbox}) { log("a", 1); return singbox; }`, "onGenerate", Object{"singbox": Object{}}); e != nil {
		t.Fatal(e)
	}
	if len(lines) != 1 || lines[0] != "a 1" {
		t.Fatalf("%v", lines)
	}
	if _, e := RunHook(ctx, `export function onGenerate({singbox}) { log(singbox); return singbox; }`, "onGenerate", Object{"singbox": Object{"a": 1}}); e != nil {
		t.Fatal(e)
	}
	if len(lines) != 2 || !strings.Contains(lines[1], `"a": 1`) {
		t.Fatalf("%v", lines)
	}
}

func TestEmptyProfileIsAllowed(t *testing.T) {
	c := Config{
		Snippets: []Snippet{{ID: "s", Key: "base", Name: "Base", Source: SourceLocal, Content: `{"outbounds":[]}`}},
		Profiles: []Profile{{ID: "p1", Name: "Empty"}, {ID: "p2", Name: "Main", Snippets: []string{"s"}}},
	}
	if e := c.Validate(); e != nil {
		t.Fatal(e)
	}
	if _, _, e := (Service{}).Generate(context.Background(), c, c.Profiles[0], false); e == nil || !strings.Contains(e.Error(), "no snippets") {
		t.Fatalf("empty profile should report missing snippets, got %v", e)
	}
	if _, _, e := (Service{}).Generate(context.Background(), c, c.Profiles[1], false); e != nil {
		t.Fatal(e)
	}
}

func TestRemoveSnippetClearsReferences(t *testing.T) {
	c := Config{
		Snippets: []Snippet{
			{ID: "a", Key: "a", Name: "A", Source: SourceLocal, Content: `{"outbounds":[]}`},
			{ID: "b", Key: "b", Name: "B", Source: SourceLocal, Content: `{"outbounds":[]}`},
		},
		Profiles: []Profile{
			{ID: "p1", Name: "One", Snippets: []string{"a", "b"}},
			{ID: "p2", Name: "Two", Snippets: []string{"a"}},
			{ID: "p3", Name: "Empty"},
		},
	}
	c.RemoveSnippet("a")
	if len(c.Snippets) != 1 || c.Snippets[0].ID != "b" {
		t.Fatalf("snippets: %s", Pretty(c.Snippets))
	}
	if len(c.Profiles[0].Snippets) != 1 || c.Profiles[0].Snippets[0] != "b" {
		t.Fatalf("p1: %v", c.Profiles[0].Snippets)
	}
	if len(c.Profiles[1].Snippets) != 0 {
		t.Fatalf("p2: %v", c.Profiles[1].Snippets)
	}
	if e := c.Validate(); e != nil {
		t.Fatal(e)
	}
}
