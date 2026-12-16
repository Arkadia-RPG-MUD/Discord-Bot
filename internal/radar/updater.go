package radar

import (
	"arkadia-bot/internal/accounts"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const releaseAPI = "https://api.github.com/repos/Delwing/arkadia-mapa/releases/latest"
const assetName = "map_master3.dat"
const assetRoot = "https://github.com/Delwing/arkadia-mapa/releases/download/"
const maxBinary = 128 << 20

type MapSource struct {
	Tag       string    `json:"tag"`
	AssetID   int64     `json:"asset_id"`
	SHA256    string    `json:"sha256"`
	Size      int64     `json:"size"`
	Published time.Time `json:"published_at"`
	Installed time.Time `json:"installed_at"`
}
type UpdateStatus struct {
	Busy    bool      `json:"busy"`
	Message string    `json:"message"`
	Checked time.Time `json:"checked_at"`
	Failed  bool      `json:"failed"`
}
type mapStatus struct {
	UpdateStatus
	Source     *MapSource `json:"source"`
	Ready      bool       `json:"ready"`
	Revision   uint64     `json:"revision"`
	CanUpdate  bool       `json:"can_update"`
	AutoUpdate bool       `json:"auto_update"`
}
type releaseAsset struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Digest string `json:"digest"`
}
type release struct {
	Tag        string         `json:"tag_name"`
	Published  time.Time      `json:"published_at"`
	Draft      bool           `json:"draft"`
	Prerelease bool           `json:"prerelease"`
	Assets     []releaseAsset `json:"assets"`
}
type mapUpdater struct{ client *http.Client }

func newMapUpdater() *mapUpdater {
	return &mapUpdater{client: &http.Client{Timeout: 90 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		h := r.URL.Hostname()
		if len(via) >= 5 || r.URL.Scheme != "https" || (h != "github.com" && h != "api.github.com" && h != "release-assets.githubusercontent.com" && h != "objects.githubusercontent.com" && h != "github-releases.githubusercontent.com") {
			return fmt.Errorf("unexpected GitHub redirect")
		}
		return nil
	}}}
}
func (u *mapUpdater) get(ctx context.Context, address string) (*http.Response, error) {
	r, e := http.NewRequestWithContext(ctx, "GET", address, nil)
	if e != nil {
		return nil, e
	}
	r.Header.Set("User-Agent", "ArkadiaBot-map-updater")
	if address == releaseAPI {
		r.Header.Set("Accept", "application/vnd.github+json")
		r.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	} else {
		r.Header.Set("Accept", "application/octet-stream")
	}
	resp, e := u.client.Do(r)
	if e != nil {
		return nil, e
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, fmt.Errorf("GitHub HTTP %d", resp.StatusCode)
	}
	return resp, nil
}

var validTag = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

func (u *mapUpdater) latest(ctx context.Context) (release, releaseAsset, error) {
	var r release
	var a releaseAsset
	resp, e := u.get(ctx, releaseAPI)
	if e != nil {
		return r, a, e
	}
	defer resp.Body.Close()
	b, e := io.ReadAll(io.LimitReader(resp.Body, (2<<20)+1))
	if e != nil {
		return r, a, e
	}
	if len(b) > 2<<20 {
		return r, a, fmt.Errorf("release response too large")
	}
	if e = json.Unmarshal(b, &r); e != nil {
		return r, a, e
	}
	if !validTag.MatchString(r.Tag) || r.Draft || r.Prerelease {
		return r, a, fmt.Errorf("unexpected release tag/state")
	}
	for _, v := range r.Assets {
		if v.Name == assetName {
			if v.ID <= 0 || v.Size <= 0 || v.Size > maxBinary {
				return r, a, fmt.Errorf("invalid map asset")
			}
			return r, v, nil
		}
	}
	return r, a, fmt.Errorf("release %s has no %s", r.Tag, assetName)
}
func (s *Service) isAdmin(u, p string) bool {
	return s.cfg.AdminPassword != "" && eq(u, s.cfg.AdminUser) && eq(p, s.cfg.AdminPassword)
}
func (s *Service) status(admin bool) mapStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return mapStatus{s.updateStatus, s.source, s.source != nil, s.revision, admin, s.cfg.AutoUpdate}
}

// StartUpdate runs one bounded update. It returns immediately so HTTP handlers
// and the other bot modules are not blocked by a large download.
func (s *Service) StartUpdate() bool {
	s.mu.Lock()
	if s.updateStatus.Busy {
		s.mu.Unlock()
		return false
	}
	s.updateStatus.Busy = true
	s.updateStatus.Failed = false
	s.updateStatus.Message = "Sprawdzanie wydania GitHub..."
	s.mu.Unlock()
	log.Print("Radar map check started (Delwing/arkadia-mapa)")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
		defer cancel()
		msg, e := s.refreshMap(ctx)
		s.mu.Lock()
		s.updateStatus.Busy = false
		s.updateStatus.Checked = time.Now().UTC()
		s.updateStatus.Failed = e != nil
		if e != nil {
			if s.source != nil {
				s.updateStatus.Message = "Aktualizacja nieudana. Dotychczasowa mapa pozostaje bez zmian; sprawdz logi."
			} else {
				s.updateStatus.Message = "Aktualizacja nieudana. Brak lokalnej mapy; sprawdz logi."
			}
		} else {
			s.updateStatus.Message = msg
		}
		s.mu.Unlock()
		if e != nil {
			log.Printf("Radar map update: %v", e)
		} else {
			log.Printf("Radar map update: %s; %s", msg, s.Summary())
		}
	}()
	return true
}
func (s *Service) refreshMap(ctx context.Context) (string, error) {
	u := s.upstream
	rel, asset, e := u.latest(ctx)
	if e != nil {
		return "", e
	}
	s.mu.Lock()
	old := s.source
	s.mu.Unlock()
	if old != nil && old.Tag == rel.Tag && old.AssetID == asset.ID && (asset.Digest == "" || strings.EqualFold(asset.Digest, "sha256:"+old.SHA256)) {
		if st, err := os.Stat(s.binaryPath(old.SHA256)); err == nil && st.Size() == old.Size {
			return "Mapa aktualna: " + rel.Tag, nil
		}
	}
	s.mu.Lock()
	s.updateStatus.Message = "Pobieranie mapy DAT " + rel.Tag + "..."
	s.mu.Unlock()
	dir := filepath.Dir(s.cfg.MapFile)
	if e = os.MkdirAll(dir, 0700); e != nil {
		return "", e
	}
	tmp, e := os.MkdirTemp(dir, ".radar-map-")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(tmp)
	dat := filepath.Join(tmp, assetName)
	resp, e := u.get(ctx, assetRoot+url.PathEscape(rel.Tag)+"/"+assetName)
	if e != nil {
		return "", e
	}
	f, e := os.OpenFile(dat, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		resp.Body.Close()
		return "", e
	}
	hash := sha256.New()
	n, e := io.Copy(io.MultiWriter(f, hash), io.LimitReader(resp.Body, maxBinary+1))
	resp.Body.Close()
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return "", e
	}
	if closeErr != nil {
		return "", closeErr
	}
	if n != asset.Size || n > maxBinary {
		return "", fmt.Errorf("map size mismatch")
	}
	digest := hex.EncodeToString(hash.Sum(nil))
	if asset.Digest != "" && !strings.EqualFold(asset.Digest, "sha256:"+digest) {
		return "", fmt.Errorf("map checksum mismatch")
	}
	if e = checkHeader(dat); e != nil {
		return "", e
	}
	source := &MapSource{Tag: rel.Tag, AssetID: asset.ID, SHA256: digest, Size: n, Published: rel.Published, Installed: time.Now().UTC()}
	// The immutable binary is installed before the manifest. The manifest is the commit point.
	meta := filepath.Join(tmp, "manifest.json")
	f, e = os.OpenFile(meta, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return "", e
	}
	e = json.NewEncoder(f).Encode(source)
	if e == nil {
		e = f.Sync()
	}
	closeErr = f.Close()
	if e != nil {
		return "", e
	}
	if closeErr != nil {
		return "", closeErr
	}
	if e = ctx.Err(); e != nil {
		return "", e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if e = os.Rename(dat, s.binaryPath(digest)); e != nil {
		return "", e
	}
	syncDir(dir)
	if e = os.Rename(meta, s.cfg.MapFile+".meta.json"); e != nil {
		return "", e
	}
	syncDir(dir)
	s.source = source
	s.revision++
	// Keep prior versions on disk for recovery and clients already downloading them.
	return "Zainstalowano mape " + rel.Tag, nil
}

var validDigest = regexp.MustCompile(`^[a-f0-9]{64}$`)

func (s *Service) binaryPath(digest string) string { return s.cfg.MapFile + "." + digest + ".dat" }
func syncDir(dir string) {
	if d, e := os.Open(dir); e == nil {
		_ = d.Sync()
		_ = d.Close()
	}
}
func checkHeader(path string) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	var v uint32
	if e = binary.Read(f, binary.BigEndian, &v); e != nil {
		return e
	}
	if v < 16 || v > 20 {
		return fmt.Errorf("unsupported Mudlet DAT version %d", v)
	}
	return nil
}
func (s *Service) loadCache() error {
	var m MapSource
	if e := readJSON(s.cfg.MapFile+".meta.json", 64<<10, &m); e != nil {
		return e
	}
	if !validDigest.MatchString(m.SHA256) || !validTag.MatchString(m.Tag) || m.Size < 4 || m.Size > maxBinary {
		return fmt.Errorf("invalid map manifest")
	}
	path := s.binaryPath(m.SHA256)
	if e := checkHeader(path); e != nil {
		return e
	}
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	h := sha256.New()
	n, e := io.Copy(h, io.LimitReader(f, maxBinary+1))
	if e != nil {
		return e
	}
	if n != m.Size || hex.EncodeToString(h.Sum(nil)) != m.SHA256 {
		return fmt.Errorf("map cache checksum mismatch")
	}
	s.source = &m
	s.revision++
	return nil
}
func (s *Service) serveMap(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	source := s.source
	if source == nil {
		s.mu.Unlock()
		http.Error(w, "DAT map not installed", 503)
		return
	}
	if want := r.URL.Query().Get("sha"); want != "" && want != source.SHA256 {
		s.mu.Unlock()
		http.Error(w, "map version changed; refresh status", 409)
		return
	}
	f, e := os.Open(s.binaryPath(source.SHA256))
	s.mu.Unlock()
	if e != nil {
		http.Error(w, "map unavailable", 503)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("ETag", `"`+source.SHA256+`"`)
	http.ServeContent(w, r, assetName, source.Installed, f)
}
func (s *Service) updateHTTP(w http.ResponseWriter, r *http.Request) {
	common(w)
	if r.Method != "POST" {
		http.Error(w, "POST required", 405)
		return
	}
	u, p, ok := r.BasicAuth()
	admin := ok && s.isAdmin(u, p)
	if s.cfg.AccountMode {
		a, valid := accounts.Principal(r)
		if !valid {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		if !a.Admin || !a.Can("map") {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		admin = true
	}
	if !admin {
		w.Header().Set("WWW-Authenticate", `Basic realm="Arkadia map administration"`)
		http.Error(w, "administrator required", 401)
		return
	}
	// Non-simple custom header blocks cross-origin HTML forms and fetches without CORS.
	if r.Header.Get("X-Arkadia-Map-Update") != "1" {
		http.Error(w, "invalid update request", 403)
		return
	}
	if origin := r.Header.Get("Sec-Fetch-Site"); origin != "" && origin != "same-origin" {
		http.Error(w, "cross-origin request", 403)
		return
	}
	if !s.StartUpdate() {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(409)
		jsonOut(w, s.status(true))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(202)
	jsonOut(w, s.status(true))
}

func (s *Service) AutoUpdateEnabled() bool { return s.cfg.AutoUpdate }
