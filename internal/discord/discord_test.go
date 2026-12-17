package discord

import (
	"arkadia-bot/internal/catalog"
	"arkadia-bot/internal/core"
	"arkadia-bot/internal/timer"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSignedInteractions(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	r := core.New()
	s, _ := timer.Open(filepath.Join(t.TempDir(), "db.json"))
	r.Register(&timer.Service{Store: s, Config: timer.Config{Guild: "OHM", KeyHours: 120, MagicHours: 120, Zone: time.UTC}, Now: time.Now})
	h := Handler{Router: r, PublicKey: pub, Guild: "g", Roles: map[string]bool{"r": true}, Zone: time.UTC}
	send := func(body string, signed bool) (int, M) {
		t.Helper()
		req := httptest.NewRequest("POST", "/discord/interactions", strings.NewReader(body))
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		req.Header.Set("X-Signature-Timestamp", ts)
		if signed {
			req.Header.Set("X-Signature-Ed25519", hex.EncodeToString(ed25519.Sign(priv, []byte(ts+body))))
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		var out M
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	if code, _ := send(`{"type":1}`, false); code != 401 {
		t.Fatal(code)
	}
	if code, out := send(`{"type":1}`, true); code != 200 || out["type"] != float64(1) {
		t.Fatal(code, out)
	}
	body := `{"type":2,"guild_id":"g","member":{"roles":["r"],"user":{"id":"u"}},"data":{"name":"bot","options":[{"name":"timer","options":[{"name":"add","options":[{"name":"kind","value":"magic"},{"name":"name","value":"Amulet"}]}]}]}}`
	if _, out := send(strings.Replace(body, `["r"]`, `["wrong"]`, 1), true); len(s.List()) != 0 || out["type"] != float64(4) {
		t.Fatal(out)
	}
	if _, out := send(body, true); len(s.List()) != 1 || out["type"] != float64(4) {
		t.Fatal(out)
	}
	id := s.List()[0].ID
	component := `{"type":3,"guild_id":"g","member":{"roles":["r"],"user":{"id":"u"}},"data":{"custom_id":"timer:edit:` + id + `:1"}}`
	if _, out := send(component, true); out["type"] != float64(9) {
		t.Fatal(out)
	}
	modal := `{"type":5,"guild_id":"g","member":{"roles":["r"],"user":{"id":"u"}},"data":{"custom_id":"timer:save:` + id + `:1","components":[{"type":18,"component":{"custom_id":"hours","value":"192"}}]}}`
	if _, out := send(modal, true); out["type"] != float64(7) || s.List()[0].Hours != 192 {
		t.Fatal(out)
	}
}

func TestCatalogAutocomplete(t *testing.T) {
	c, e := catalog.Load("")
	if e != nil {
		t.Fatal(e)
	}
	r := core.New()
	r.Register(&timer.Service{Catalog: c, Now: time.Now})
	h := Handler{Router: r, Guild: "g", Roles: map[string]bool{"r": true}}
	var i Interaction
	json.Unmarshal([]byte(`{"type":4,"guild_id":"g","member":{"roles":["r"],"user":{"id":"u"}},"data":{"name":"bot","options":[{"name":"timer","options":[{"name":"add","options":[{"name":"name","value":"złoty klucz","focused":true}]}]}]}}`), &i)
	out := h.handle(context.Background(), i)
	if out["type"] != 8 {
		t.Fatal(out)
	}
	choices := out["data"].(M)["choices"].([]M)
	if len(choices) != 1 || choices[0]["value"] != "zloty klucz" {
		t.Fatal(out)
	}
}

func TestListEditingAndPagination(t *testing.T) {
	r := core.New()
	s, _ := timer.Open(filepath.Join(t.TempDir(), "db.json"))
	now := time.Date(2026, 12, 12, 14, 35, 0, 0, time.UTC)
	r.Register(&timer.Service{Store: s, Config: timer.Config{Guild: "WKS", KeyHours: 120, MagicHours: 120, Zone: time.UTC}, Now: func() time.Time { return now }})
	h := Handler{Router: r, Guild: "g", Roles: map[string]bool{"r": true}, Zone: time.UTC}
	for n := 0; n < 12; n++ {
		_, e := r.Execute(context.Background(), core.Request{Module: "timer", Command: "add", Params: map[string]string{"name": "Key " + strconv.Itoa(n), "kind": "key", "hours": strconv.Itoa(n + 1)}})
		if e != nil {
			t.Fatal(e)
		}
	}
	send := func(typ int, data M) M {
		t.Helper()
		b, _ := json.Marshal(M{"type": typ, "guild_id": "g", "member": M{"roles": []string{"r"}, "user": M{"id": "u"}}, "data": data})
		var i Interaction
		_ = json.Unmarshal(b, &i)
		return h.handle(context.Background(), i)
	}
	out := h.list(context.Background(), "", 0, false)
	d := out["data"].(M)
	text := d["embeds"].([]M)[0]["description"].(string)
	if !strings.Contains(text, "1/3") || strings.Index(text, "Key 0") > strings.Index(text, "Key 1") || len(text) > 2000 {
		t.Fatal(text)
	}
	rows := d["components"].([]M)
	opts := rows[0]["components"].([]M)[0]["options"].([]M)
	if len(opts) != 5 {
		t.Fatal(opts)
	}
	val := opts[0]["value"].(string)
	id := strings.Split(val, ":")[0]
	modal := send(3, M{"custom_id": "timer:pick:all:0", "values": []string{val}})
	if modal["type"] != 9 {
		t.Fatal(modal)
	}
	save := send(5, M{"custom_id": modal["data"].(M)["custom_id"], "components": []M{{"type": 18, "component": M{"custom_id": "hours", "value": "100"}}}})
	if save["type"] != 7 || strings.Contains(save["data"].(M)["embeds"].([]M)[0]["description"].(string), id) {
		t.Fatal(save)
	}
	next := send(3, M{"custom_id": "timer:nav:all:2:2"})
	if next["type"] != 7 || !strings.Contains(next["data"].(M)["embeds"].([]M)[0]["description"].(string), id) {
		t.Fatal(next)
	}
	stale := send(3, M{"custom_id": "timer:pick:all:0", "values": []string{val}})
	if stale["type"] != 4 {
		t.Fatal(stale)
	}
	del := send(3, M{"custom_id": "timer:delete:" + id + ":2"})
	if del["type"] != 7 || len(s.List()) != 12 {
		t.Fatal(del)
	}
}

func TestGuildWideCommandsAndOutputRouting(t *testing.T) {
	ctx := context.Background()
	r := core.New()
	s, err := timer.Open(filepath.Join(t.TempDir(), "db.json"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := catalog.Load("")
	if err != nil {
		t.Fatal(err)
	}
	r.Register(&timer.Service{Store: s, Catalog: c, Config: timer.Config{Guild: "WKS", KeyHours: 120, MagicHours: 120, Zone: time.UTC}, Now: time.Now})
	b := NewBoard(r, "g", "board", "test", "")
	b.state = boardState{Channel: "board", ID: "456"}
	b.publishLink()
	h := Handler{Board: b, Router: r, Guild: "g", Channel: "board", Roles: map[string]bool{"r1": true, "r2": true}, Zone: time.UTC, PublicCards: true}
	slash := func(cmd string, options ...M) M {
		return M{"name": "bot", "options": []M{{"name": "timer", "options": []M{{"name": cmd, "options": options}}}}}
	}
	send := func(typ int, guild, channel, role string, data M) M {
		t.Helper()
		raw, _ := json.Marshal(M{"type": typ, "guild_id": guild, "channel_id": channel, "member": M{"roles": []string{role}, "user": M{"id": "u"}}, "data": data})
		var i Interaction
		if err := json.Unmarshal(raw, &i); err != nil {
			t.Fatal(err)
		}
		return h.handle(ctx, i)
	}
	add := slash("add", M{"name": "name", "value": "zloty klucz"})
	for _, bad := range []struct{ g, ch, r string }{{"other", "general", "r1"}, {"", "general", "r1"}, {"g", "general", "wrong"}} {
		out := send(2, bad.g, bad.ch, bad.r, add)
		if len(s.List()) != 0 || out["data"].(M)["content"] != "Brak uprawnień do rejestru gildii." {
			t.Fatal(out)
		}
	}
	for _, ch := range []string{"general", "board", "reminders"} {
		out := send(2, "g", ch, "r2", add)
		d := out["data"].(M)
		if out["type"] != 4 || (ch == "board" && (d["flags"] != nil || d["embeds"] == nil)) ||
			(ch != "board" && (d["flags"] != 64 || d["embeds"] != nil)) {
			t.Fatal(out)
		}
	}
	if len(s.List()) != 3 {
		t.Fatal(s.List())
	}
	out := send(2, "g", "general", "r1", slash("list"))
	if out["data"].(M)["flags"] != 64 || !strings.Contains(out["data"].(M)["content"].(string), b.Link()) {
		t.Fatal(out)
	}
	out = send(4, "g", "general", "r1", slash("add", M{"name": "name", "value": "zloty klucz", "focused": true}))
	if out["type"] != 8 || len(out["data"].(M)["choices"].([]M)) == 0 {
		t.Fatal(out)
	}
	out = send(4, "g", "general", "wrong", slash("add", M{"name": "name", "value": "zloty klucz", "focused": true}))
	if out["type"] != 8 || len(out["data"].(M)["choices"].([]M)) != 0 {
		t.Fatal(out)
	}
	id := s.List()[0].ID
	out = send(2, "g", "general", "r1", slash("show", M{"name": "id", "value": id}))
	if out["data"].(M)["flags"] != 64 {
		t.Fatal(out)
	}
	out = send(3, "g", "general", "r1", M{"custom_id": "timer:edit:" + id + ":1"})
	if out["type"] != 9 {
		t.Fatal(out)
	}
	out = send(5, "g", "general", "r1", M{"custom_id": "timer:save:" + id + ":1", "components": []M{{"type": 18, "component": M{"custom_id": "hours", "value": "144"}}}})
	if out["type"] != 7 {
		t.Fatal(out)
	}
	// The old public-card mode never publishes in an arbitrary command channel.
	h.Board = nil
	out = send(2, "g", "general", "r1", slash("show", M{"name": "id", "value": id}))
	if out["data"].(M)["flags"] != 64 {
		t.Fatal(out)
	}
	out = send(2, "g", "board", "r1", slash("show", M{"name": "id", "value": id}))
	if _, ok := out["data"].(M)["flags"]; ok {
		t.Fatal(out)
	}
}

func TestDoneFromSharedKeyList(t *testing.T) {
	ctx := context.Background()
	r := core.New()
	store, err := timer.Open(filepath.Join(t.TempDir(), "timers.json"))
	if err != nil { t.Fatal(err) }
	r.Register(&timer.Service{Store: store, Config: timer.Config{Guild:"WKS", KeyHours:120, MagicHours:120, Zone:time.UTC}, Now:time.Now})
	for _,kind := range []string{"key","magic"} {
		if _,err:=r.Execute(ctx,core.Request{Module:"timer",Command:"add",Params:map[string]string{"name":kind,"kind":kind}});err!=nil { t.Fatal(err) }
	}
	h:=Handler{Router:r,Guild:"g",Roles:map[string]bool{"r":true}}
	rows:=h.list(ctx,"",0,true)["data"].(M)["components"].([]M)
	menu:=rows[1]["components"].([]M)[0]
	opts:=menu["options"].([]M)
	if menu["custom_id"]!="timer:finish" || len(opts)!=1 { t.Fatal(menu) }
	var i Interaction
	i.Type,i.Guild,i.Member.User.ID=3,"g","user"
	i.Data.CustomID="timer:finish"
	i.Data.Values=[]string{opts[0]["value"].(string)}
	if d:=h.handle(ctx,i)["data"].(M);d["components"]!=nil { t.Fatal("unauthorized",d) }
	i.Member.Roles=[]string{"r"}
	reply:=h.handle(ctx,i)
	data:=reply["data"].(M)
	if reply["type"]!=4 || data["flags"]!=64 { t.Fatal(reply) }
	if len(h.list(ctx,"",0,false)["data"].(M)["components"].([]M))!=3 { t.Fatal("premature completion") }
	i.Data.CustomID=data["components"].([]M)[0]["components"].([]M)[0]["custom_id"].(string)
	i.Data.Values=nil
	if result:=h.handle(ctx,i);result["type"]!=7 { t.Fatal(result) }
	if result:=h.handle(ctx,i);result["type"]!=4 { t.Fatal("duplicate completion") }
	archive:=h.list(ctx,"archive",0,false)["data"].(M)
	if !strings.Contains(archive["embeds"].([]M)[0]["description"].(string),"Zrobiony") { t.Fatal(archive) }
	for _,item:=range store.List() {
		if item.Kind=="key" && (!item.Done || item.UpdatedBy!="discord/user") { t.Fatal(item) }
		if item.Kind=="magic" && item.Archived { t.Fatal(item) }
	}
}
