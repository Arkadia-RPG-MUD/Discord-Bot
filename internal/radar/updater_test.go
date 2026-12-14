package radar

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func fakeUpdater(t *testing.T, s *Service) *int {
	t.Helper()
	calls := 0
	binary := "test binary"
	hash := sha256.Sum256([]byte(binary))
	s.upstream.client = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		var body string
		switch r.URL.String() {
		case releaseAPI:
			body = fmt.Sprintf(`{"tag_name":"0.99.0","assets":[{"id":42,"name":"map_master3.dat","size":%d,"digest":"sha256:%x"}]}`, len(binary), hash)
		case assetRoot + "0.99.0/" + assetName:
			calls++
			body = binary
		default:
			t.Errorf("unexpected URL %s", r.URL)
			return nil, fmt.Errorf("unexpected URL")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	s.upstream.convert = func(ctx context.Context, in, out string) error {
		b, e := os.ReadFile(in)
		if e != nil {
			return e
		}
		if string(b) != binary {
			return fmt.Errorf("bad binary")
		}
		return os.WriteFile(out, []byte(`{"areas":[{"id":2,"name":"New"}],"rooms":[{"id":10,"area":2,"x":5,"y":0,"z":1},{"id":99,"area":2,"x":6,"y":0,"z":1}]}`), 0600)
	}
	return &calls
}
func TestRefreshMapAndCache(t *testing.T) {
	s := fixture(t)
	calls := fakeUpdater(t, s)
	now := time.Now()
	seq := now.UnixMilli()
	if req(s, "POST", "/api/v1/map/position", fmt.Sprintf(`{"room_id":10,"seq":%d,"active":true}`, seq), secret, false).Code != 200 {
		t.Fatal("position")
	}
	if _, e := s.refreshMap(context.Background()); e != nil {
		t.Fatal(e)
	}
	if *calls != 1 || s.status(false).Source.Tag != "0.99.0" || s.snapshot()[0].Area != 2 || s.snapshot()[0].Z != 1 {
		t.Fatal("not updated")
	}
	if _, e := s.refreshMap(context.Background()); e != nil || *calls != 1 {
		t.Fatal("unnecessary download", e)
	}
	reopened, e := Open(s.cfg)
	if e != nil || reopened.status(false).Source.Tag != "0.99.0" || reopened.rooms[99].ID != 99 {
		t.Fatal("cache", e)
	}
}
func TestFailureRetainsCache(t *testing.T) {
	s := fixture(t)
	fakeUpdater(t, s)
	before, _ := os.ReadFile(s.cfg.MapFile)
	s.upstream.convert = func(context.Context, string, string) error { return fmt.Errorf("conversion failed") }
	if _, e := s.refreshMap(context.Background()); e == nil {
		t.Fatal("expected error")
	}
	after, _ := os.ReadFile(s.cfg.MapFile)
	if string(before) != string(after) || s.rooms[11].ID != 11 || s.source != nil {
		t.Fatal("cache changed")
	}
	s.upstream.convert = func(ctx context.Context, in, out string) error {
		return os.WriteFile(out, []byte(`{"rooms":[]}`), 0600)
	}
	if _, e := s.refreshMap(context.Background()); e == nil {
		t.Fatal("invalid map accepted")
	}
	after, _ = os.ReadFile(s.cfg.MapFile)
	if string(before) != string(after) {
		t.Fatal("cache changed")
	}
}
func TestMapUpdateHTTP(t *testing.T) {
	s := fixture(t)
	fakeUpdater(t, s)
	m := http.NewServeMux()
	s.Register(m)
	hit := func(method, path, user, pass string, header bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		if user != "" {
			r.SetBasicAuth(user, pass)
		}
		if header {
			r.Header.Set("X-Arkadia-Map-Update", "1")
		}
		w := httptest.NewRecorder()
		m.ServeHTTP(w, r)
		return w
	}
	path := "/radar/admin/update"
	if hit("POST", path, "radar", "viewer-secret-1234", true).Code != 401 || hit("POST", path, "admin", "admin-secret-12345", false).Code != 403 || hit("GET", path, "admin", "admin-secret-12345", true).Code != 405 {
		t.Fatal("auth or method")
	}
	if hit("GET", "/radar/admin", "radar", "viewer-secret-1234", false).Code != 401 {
		t.Fatal("admin page")
	}
	if hit("POST", path, "admin", "admin-secret-12345", true).Code != 202 {
		t.Fatal("start")
	}
	deadline := time.Now().Add(5 * time.Second)
	for s.status(false).Busy && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	w := hit("GET", "/api/v1/map/status", "radar", "viewer-secret-1234", false)
	var status mapStatus
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &status) != nil || status.Busy || status.Failed || status.Source == nil || status.CanUpdate {
		t.Fatal(w.Body.String())
	}
}
func TestMissingCacheDoesNotPreventStartup(t *testing.T) {
	s := fixture(t)
	os.Remove(s.cfg.MapFile)
	empty, e := Open(s.cfg)
	if e != nil || empty.status(false).Rooms != 0 {
		t.Fatal(e)
	}
	fakeUpdater(t, empty)
	if _, e = empty.refreshMap(context.Background()); e != nil || empty.status(false).Rooms != 2 {
		t.Fatal(e)
	}
}
