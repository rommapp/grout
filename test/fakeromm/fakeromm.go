package fakeromm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
)

type Call struct {
	Method string
	Path   string
	Query  string
	Auth   string
}

type TokenReply struct {
	State romm.PairState
	Token romm.DeviceToken
}

type DeviceRequest struct {
	Method   string
	DeviceID string
	Body     map[string]any
}

type Collection struct {
	ID        string
	Name      string
	RomIDs    []int
	UpdatedAt time.Time
}

type Server struct {
	srv    *httptest.Server
	Client *romm.Client

	mu          sync.Mutex
	Platforms   []romm.Platform
	Roms        []romm.Rom
	Collections map[romm.CollectionKind][]Collection
	Hidden      map[int]bool
	OmitTotal   bool

	Content         map[int][]byte
	FirmwareList    []romm.Firmware
	FirmwareContent map[int][]byte
	Details         map[int]romm.RomDetail
	ChannelFiles    map[int]int
	Assets          map[string][]byte
	Channels        []romm.Channel
	Saves           map[int][]byte
	Held            map[string]map[string]int
	snapshotsByID   map[int]romm.Snapshot
	snapshotsQuery  url.Values
	saveNames       map[int]string
	saveRecords     []romm.Save
	contentDelay    time.Duration
	declaredLength  map[int]int

	calls      []Call
	pageCounts map[int]int

	failAfter    map[int]int
	failPaths    map[string]bool
	pathStatus   map[string]int
	failOnce     map[string]int
	pathHooks    map[string]func()
	beforePage   func(platformID, offset int)
	Clock        time.Time
	version      string
	snapshots    bool
	unauthorized bool

	deviceInit     romm.DeviceInit
	initRequests   []romm.DeviceInitRequest
	tokenReplies   []TokenReply
	tokenHook      func()
	exchangeCodes  map[string]romm.ClientToken
	exchangeStatus int
	username       string
	rejected       map[string]bool
	deviceRequests []DeviceRequest
	nextDevice     int
}

func New(t *testing.T) *Server {
	t.Helper()
	return start(t, httptest.NewServer)
}

func NewTLS(t *testing.T) *Server {
	t.Helper()
	return start(t, httptest.NewTLSServer)
}

func start(t *testing.T, listen func(http.Handler) *httptest.Server) *Server {
	t.Helper()
	f := &Server{
		Collections: map[romm.CollectionKind][]Collection{},
		Hidden:      map[int]bool{},
		Saves:       map[int][]byte{},
		Held:        map[string]map[string]int{},

		snapshotsByID: map[int]romm.Snapshot{},
		saveNames:     map[int]string{},
		pageCounts:    map[int]int{},
		failAfter:     map[int]int{},
		failPaths:     map[string]bool{},
		pathStatus:    map[string]int{},
		failOnce:      map[string]int{},
		pathHooks:     map[string]func(){},
		version:       "5.0.0",
		snapshots:     true,
		deviceInit: romm.DeviceInit{
			DeviceCode:               "device-code",
			UserCode:                 "WXYZ-2345",
			VerificationPath:         "/pair",
			VerificationPathComplete: "/pair?code=WXYZ-2345",
			ExpiresIn:                900,
			Interval:                 5,
		},
		exchangeCodes: map[string]romm.ClientToken{},
		rejected:      map[string]bool{},
	}
	f.srv = listen(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	f.Client = romm.New(romm.Options{BaseURL: f.srv.URL, InsecureSkipVerify: f.srv.TLS != nil})
	return f
}

func (f *Server) URL() string {
	return f.srv.URL
}

func (f *Server) Close() {
	f.srv.Close()
}

func (f *Server) Mutate(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn()
}

func (f *Server) SetContentDelay(d time.Duration) {
	f.Mutate(func() { f.contentDelay = d })
}

func (f *Server) SetContentLength(romID, n int) {
	f.Mutate(func() {
		if f.declaredLength == nil {
			f.declaredLength = map[int]int{}
		}
		f.declaredLength[romID] = n
	})
}

func (f *Server) SetFailAfter(platformID, n int) {
	f.Mutate(func() { f.failAfter[platformID] = n })
}

func (f *Server) ClearFailAfter(platformID int) {
	f.Mutate(func() { delete(f.failAfter, platformID) })
}

func (f *Server) FailPath(path string) {
	f.Mutate(func() { f.failPaths[path] = true })
}

func (f *Server) SetPathStatus(path string, code int) {
	f.Mutate(func() { f.pathStatus[path] = code })
}

func (f *Server) SetPathHook(path string, fn func()) {
	f.Mutate(func() { f.pathHooks[path] = fn })
}

func (f *Server) FailTimes(path string, n int) {
	f.Mutate(func() { f.failOnce[path] = n })
}

func (f *Server) SetBeforePage(fn func(platformID, offset int)) {
	f.Mutate(func() { f.beforePage = fn })
}

func (f *Server) SetClock(t time.Time) {
	f.Mutate(func() { f.Clock = t })
}

func (f *Server) SetHeartbeat(version string, snapshots bool) {
	f.Mutate(func() {
		f.version = version
		f.snapshots = snapshots
	})
}

func (f *Server) SetUnauthorized(v bool) {
	f.Mutate(func() { f.unauthorized = v })
}

func (f *Server) SetDeviceInit(d romm.DeviceInit) {
	f.Mutate(func() { f.deviceInit = d })
}

func (f *Server) InitRequests() []romm.DeviceInitRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]romm.DeviceInitRequest(nil), f.initRequests...)
}

func (f *Server) SetTokenReplies(replies ...TokenReply) {
	f.Mutate(func() { f.tokenReplies = append([]TokenReply(nil), replies...) })
}

func (f *Server) SetTokenHook(fn func()) {
	f.Mutate(func() { f.tokenHook = fn })
}

func (f *Server) AddExchangeCode(code string, tok romm.ClientToken) {
	f.Mutate(func() { f.exchangeCodes[code] = tok })
}

func (f *Server) SetExchangeStatus(code int) {
	f.Mutate(func() { f.exchangeStatus = code })
}

func (f *Server) SetUsername(name string) {
	f.Mutate(func() { f.username = name })
}

func (f *Server) RejectToken(token string) {
	f.Mutate(func() { f.rejected["Bearer "+token] = true })
}

func (f *Server) DeviceRequests() []DeviceRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]DeviceRequest(nil), f.deviceRequests...)
}

func (f *Server) Calls() []Call {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Call(nil), f.calls...)
}

func (f *Server) CallsTo(path string) []Call {
	var out []Call
	for _, c := range f.Calls() {
		if c.Path == path {
			out = append(out, c)
		}
	}
	return out
}

func (f *Server) RomPages(platformID int) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pageCounts[platformID]
}

func Roms(platformID, firstID, n int, at time.Time) []romm.Rom {
	out := make([]romm.Rom, 0, n)
	for i := 0; i < n; i++ {
		id := firstID + i
		out = append(out, romm.Rom{ID: id, PlatformID: platformID, Name: fmt.Sprintf("game %d", id), UpdatedAt: at})
	}
	return out
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func parseAfter(q string) (time.Time, bool) {
	if q == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, q)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func (f *Server) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	auth := r.Header.Get("Authorization")
	f.calls = append(f.calls, Call{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, Auth: auth})
	forced := f.failPaths[r.URL.Path]
	if f.failOnce[r.URL.Path] > 0 {
		f.failOnce[r.URL.Path]--
		forced = true
	}
	status := f.pathStatus[r.URL.Path]
	clock := f.Clock
	unauthorized := (f.unauthorized || f.rejected[auth]) && r.URL.Path != "/api/heartbeat"
	hook := f.pathHooks[r.URL.Path]
	f.mu.Unlock()
	if hook != nil {
		hook()
	}
	if !clock.IsZero() {
		w.Header().Set("Date", clock.UTC().Format(http.TimeFormat))
	}
	if unauthorized {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if status != 0 {
		http.Error(w, "forced status", status)
		return
	}
	if forced {
		http.Error(w, "forced failure", http.StatusInternalServerError)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/devices/") && r.Method == http.MethodPut {
		f.serveDeviceUpdate(w, r, strings.TrimPrefix(r.URL.Path, "/api/devices/"))
		return
	}
	f.mu.Lock()
	asset, isAsset := f.Assets[r.URL.Path]
	f.mu.Unlock()
	if isAsset {
		w.Header().Set("Content-Length", strconv.Itoa(len(asset)))
		_, _ = w.Write(asset)
		return
	}
	q := r.URL.Query()
	if id, rest, ok := splitContentPath(r.URL.Path, "/api/roms/"); ok && rest != "" {
		f.serveContent(w, r, id, rest, false)
		return
	}
	if id, rest, ok := splitContentPath(r.URL.Path, "/api/firmware/"); ok && rest != "" {
		f.serveContent(w, r, id, rest, true)
		return
	}
	if rest, ok := strings.CutPrefix(r.URL.Path, "/api/roms/"); ok {
		if id, err := strconv.Atoi(rest); err == nil {
			f.serveDetail(w, r, id)
			return
		}
	}
	if rest, ok := strings.CutPrefix(r.URL.Path, "/api/snapshots/"); ok && r.Method == http.MethodGet {
		if id, err := strconv.Atoi(rest); err == nil {
			f.serveSnapshot(w, r, id)
			return
		}
	}
	if rest, ok := strings.CutPrefix(r.URL.Path, "/api/saves/"); ok {
		if idPart, tail, _ := strings.Cut(rest, "/"); tail == "content" {
			if id, err := strconv.Atoi(idPart); err == nil {
				f.serveSaveContent(w, r, id)
				return
			}
		}
	}
	switch r.URL.Path {
	case "/api/channels":
		f.serveChannels(w, q["rom_file_id"])
	case "/api/saves":
		if r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		f.serveSaves(w, q["rom_ids"])
	case "/api/snapshots":
		switch r.Method {
		case http.MethodGet:
			f.serveSnapshots(w, q)
		case http.MethodPost:
			f.servePush(w, r)
		default:
			http.NotFound(w, r)
		}
	case "/api/auth/device/init":
		f.serveDeviceInit(w, r)
	case "/api/auth/device/token":
		f.serveDeviceToken(w)
	case "/api/client-tokens/exchange":
		f.serveExchange(w, r)
	case "/api/users/me":
		f.mu.Lock()
		name := f.username
		f.mu.Unlock()
		writeJSON(w, map[string]any{"username": name})
	case "/api/devices":
		if r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		f.serveDeviceRegister(w, r)
	case "/api/heartbeat":
		f.mu.Lock()
		body := map[string]any{
			"SYSTEM": map[string]any{"VERSION": f.version},
		}
		if f.snapshots {
			body["SAVE_SYNC"] = map[string]any{"SNAPSHOT_RETENTION": 10, "SNAPSHOT_BRANCH_LIFETIME_DAYS": 30}
		}
		f.mu.Unlock()
		writeJSON(w, body)
	case "/api/platforms":
		f.mu.Lock()
		out := append([]romm.Platform{}, f.Platforms...)
		f.mu.Unlock()
		writeJSON(w, out)
	case "/api/platforms/identifiers":
		f.mu.Lock()
		out := []int{}
		for _, p := range f.Platforms {
			out = append(out, p.ID)
		}
		f.mu.Unlock()
		writeJSON(w, out)
	case "/api/firmware":
		platformID, _ := strconv.Atoi(q.Get("platform_id"))
		f.mu.Lock()
		out := []romm.Firmware{}
		for _, fw := range f.FirmwareList {
			if fw.PlatformID == platformID {
				out = append(out, fw)
			}
		}
		f.mu.Unlock()
		writeJSON(w, out)
	case "/api/roms":
		f.serveRoms(w, q.Get("platform_ids"), q.Get("updated_after"), q.Get("limit"), q.Get("offset"), q.Get("with_total") == "true")
	case "/api/roms/identifiers":
		f.mu.Lock()
		out := []int{}
		for _, rom := range f.Roms {
			if !f.Hidden[rom.ID] {
				out = append(out, rom.ID)
			}
		}
		f.mu.Unlock()
		sort.Ints(out)
		writeJSON(w, out)
	case "/api/collections":
		f.serveCollections(w, romm.CollectionRegular, q.Get("updated_after"))
	case "/api/collections/smart":
		f.serveCollections(w, romm.CollectionSmart, q.Get("updated_after"))
	case "/api/collections/virtual":
		f.serveCollections(w, romm.CollectionVirtual, "")
	case "/api/collections/identifiers":
		f.serveCollectionIDs(w, romm.CollectionRegular)
	case "/api/collections/smart/identifiers":
		f.serveCollectionIDs(w, romm.CollectionSmart)
	case "/api/collections/virtual/identifiers":
		f.serveCollectionIDs(w, romm.CollectionVirtual)
	default:
		http.NotFound(w, r)
	}
}

func (f *Server) AddSave(romID int, s romm.Save, data []byte) {
	f.Mutate(func() {
		s.RomID = romID
		f.saveRecords = append(f.saveRecords, s)
		f.Saves[s.ID] = data
		f.saveNames[s.ID] = s.FileName
	})
}

func (f *Server) serveSaves(w http.ResponseWriter, romIDs []string) {
	want := map[int]bool{}
	for _, raw := range romIDs {
		if id, err := strconv.Atoi(raw); err == nil {
			want[id] = true
		}
	}
	f.mu.Lock()
	out := []romm.Save{}
	for _, s := range f.saveRecords {
		if want[s.RomID] {
			out = append(out, s)
		}
	}
	f.mu.Unlock()
	writeJSON(w, out)
}

func (f *Server) serveRoms(w http.ResponseWriter, platformIDs, updatedAfter, limitRaw, offsetRaw string, withTotal bool) {
	limit, _ := strconv.Atoi(limitRaw)
	offset, _ := strconv.Atoi(offsetRaw)
	want := map[int]bool{}
	first := 0
	for _, part := range strings.Split(platformIDs, ",") {
		if id, err := strconv.Atoi(part); err == nil {
			want[id] = true
			if first == 0 {
				first = id
			}
		}
	}

	f.mu.Lock()
	hook := f.beforePage
	f.mu.Unlock()
	if hook != nil {
		hook(first, offset)
	}

	f.mu.Lock()
	f.pageCounts[first]++
	failAt, failing := f.failAfter[first]
	if failing && f.pageCounts[first] == failAt {
		f.mu.Unlock()
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	after, hasAfter := parseAfter(updatedAfter)
	var matched []romm.Rom
	for _, rom := range f.Roms {
		if len(want) > 0 && !want[rom.PlatformID] {
			continue
		}
		if hasAfter && !rom.UpdatedAt.After(after) {
			continue
		}
		if f.Hidden[rom.ID] {
			continue
		}
		matched = append(matched, rom)
	}
	omitTotal := f.OmitTotal
	f.mu.Unlock()

	sort.Slice(matched, func(i, j int) bool { return matched[i].ID < matched[j].ID })
	items := []romm.Rom{}
	if offset < len(matched) {
		end := offset + limit
		if limit <= 0 || end > len(matched) {
			end = len(matched)
		}
		items = matched[offset:end]
	}
	body := map[string]any{"items": items, "limit": limit, "offset": offset}
	if withTotal && !omitTotal {
		body["total"] = len(matched)
	}
	writeJSON(w, body)
}

func collectionID(kind romm.CollectionKind, id string) any {
	if kind == romm.CollectionVirtual {
		return id
	}
	n, _ := strconv.Atoi(id)
	return n
}

func (f *Server) serveCollections(w http.ResponseWriter, kind romm.CollectionKind, updatedAfter string) {
	after, hasAfter := parseAfter(updatedAfter)
	f.mu.Lock()
	out := []map[string]any{}
	for _, c := range f.Collections[kind] {
		if hasAfter && !c.UpdatedAt.After(after) {
			continue
		}
		ids := c.RomIDs
		if ids == nil {
			ids = []int{}
		}
		out = append(out, map[string]any{
			"id":         collectionID(kind, c.ID),
			"name":       c.Name,
			"rom_ids":    ids,
			"updated_at": c.UpdatedAt,
		})
	}
	f.mu.Unlock()
	writeJSON(w, out)
}

func (f *Server) serveCollectionIDs(w http.ResponseWriter, kind romm.CollectionKind) {
	f.mu.Lock()
	out := []any{}
	for _, c := range f.Collections[kind] {
		out = append(out, collectionID(kind, c.ID))
	}
	f.mu.Unlock()
	writeJSON(w, out)
}

func (f *Server) serveDeviceInit(w http.ResponseWriter, r *http.Request) {
	var req romm.DeviceInitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad body", http.StatusUnprocessableEntity)
		return
	}
	f.mu.Lock()
	f.initRequests = append(f.initRequests, req)
	out := f.deviceInit
	f.mu.Unlock()
	writeJSON(w, out)
}

func (f *Server) serveDeviceToken(w http.ResponseWriter) {
	f.mu.Lock()
	hook := f.tokenHook
	reply := TokenReply{State: romm.PairPending}
	if len(f.tokenReplies) > 0 {
		reply = f.tokenReplies[0]
		if len(f.tokenReplies) > 1 {
			f.tokenReplies = f.tokenReplies[1:]
		}
	}
	f.mu.Unlock()
	if hook != nil {
		hook()
	}
	if reply.State != "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"detail": string(reply.State)})
		return
	}
	writeJSON(w, reply.Token)
}

func (f *Server) serveExchange(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad body", http.StatusUnprocessableEntity)
		return
	}
	f.mu.Lock()
	status := f.exchangeStatus
	tok, ok := f.exchangeCodes[req.Code]
	f.mu.Unlock()
	if status != 0 {
		http.Error(w, http.StatusText(status), status)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, tok)
}

func (f *Server) serveDeviceRegister(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "bad body", http.StatusUnprocessableEntity)
		return
	}
	f.mu.Lock()
	f.nextDevice++
	id := fmt.Sprintf("device-%d", f.nextDevice)
	f.deviceRequests = append(f.deviceRequests, DeviceRequest{Method: http.MethodPost, DeviceID: id, Body: body})
	f.mu.Unlock()
	name, _ := body["name"].(string)
	writeJSON(w, romm.DeviceRef{DeviceID: id, Name: name})
}

func (f *Server) serveDeviceUpdate(w http.ResponseWriter, r *http.Request, id string) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "bad body", http.StatusUnprocessableEntity)
		return
	}
	f.mu.Lock()
	f.deviceRequests = append(f.deviceRequests, DeviceRequest{Method: http.MethodPut, DeviceID: id, Body: body})
	f.mu.Unlock()
	writeJSON(w, map[string]any{"device_id": id})
}

func splitContentPath(path, prefix string) (int, string, bool) {
	rest, ok := strings.CutPrefix(path, prefix)
	if !ok {
		return 0, "", false
	}
	idPart, tail, ok := strings.Cut(rest, "/content/")
	if !ok {
		return 0, "", false
	}
	id, err := strconv.Atoi(idPart)
	if err != nil {
		return 0, "", false
	}
	return id, tail, true
}

func (f *Server) serveContent(w http.ResponseWriter, r *http.Request, id int, name string, firmware bool) {
	f.mu.Lock()
	source := f.Content
	if firmware {
		source = f.FirmwareContent
	}
	data, found := source[id]
	delay := f.contentDelay
	declared, overridden := f.declaredLength[id]
	f.mu.Unlock()
	if firmware || !overridden {
		declared = len(data)
	}
	if !found {
		http.NotFound(w, r)
		return
	}
	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-r.Context().Done():
			return
		}
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(declared))
	_, _ = w.Write(data)
}

func (f *Server) serveDetail(w http.ResponseWriter, r *http.Request, id int) {
	f.mu.Lock()
	detail, found := f.Details[id]
	if !found {
		for _, rom := range f.Roms {
			if rom.ID == id {
				detail, found = romm.RomDetail{Rom: rom}, true
				break
			}
		}
	}
	channel, hasChannel := f.ChannelFiles[id]
	f.mu.Unlock()
	if !found {
		http.NotFound(w, r)
		return
	}
	switch {
	case hasChannel:
		detail.ChannelFileID = &channel
	case detail.ChannelFileID == nil && len(detail.Files) > 0:
		first := detail.Files[0].ID
		detail.ChannelFileID = &first
	}
	writeJSON(w, detail)
}

func (f *Server) serveChannels(w http.ResponseWriter, romFileIDs []string) {
	want := map[int]bool{}
	for _, raw := range romFileIDs {
		if id, err := strconv.Atoi(raw); err == nil {
			want[id] = true
		}
	}
	f.mu.Lock()
	out := []romm.Channel{}
	for _, c := range f.Channels {
		if len(want) > 0 && (c.RomFileID == nil || !want[*c.RomFileID]) {
			continue
		}
		out = append(out, c)
	}
	f.mu.Unlock()
	writeJSON(w, out)
}

func (f *Server) SeedSnapshots(snaps ...romm.Snapshot) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, s := range snaps {
		f.snapshotsByID[s.ID] = s
	}
}

func (f *Server) LastSnapshotsQuery() url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.snapshotsQuery
}

func (f *Server) serveSnapshots(w http.ResponseWriter, q url.Values) {
	channel := q.Get("channel_id")
	limit := 50
	if n, err := strconv.Atoi(q.Get("limit")); err == nil && n > 0 {
		limit = n
	}
	cursor, _ := strconv.Atoi(q.Get("cursor"))
	f.mu.Lock()
	f.snapshotsQuery = q
	all := map[int]romm.Snapshot{}
	for _, c := range f.Channels {
		if c.Current != nil {
			all[c.Current.ID] = *c.Current
		}
	}
	for id, s := range f.snapshotsByID {
		all[id] = s
	}
	matched := []romm.Snapshot{}
	for _, s := range all {
		if s.ChannelID == nil || *s.ChannelID != channel {
			continue
		}
		if cursor > 0 && s.ID >= cursor {
			continue
		}
		matched = append(matched, s)
	}
	f.mu.Unlock()
	sort.Slice(matched, func(i, j int) bool { return matched[i].ID > matched[j].ID })
	if len(matched) > limit {
		matched = matched[:limit]
	}
	writeJSON(w, matched)
}

func (f *Server) serveSnapshot(w http.ResponseWriter, r *http.Request, id int) {
	q := r.URL.Query()
	f.mu.Lock()
	snap, found := f.snapshotsByID[id]
	if !found {
		for _, c := range f.Channels {
			if c.Current != nil && c.Current.ID == id {
				snap, found = *c.Current, true
				break
			}
		}
	}
	if found && q.Get("hold") == "true" && snap.ChannelID != nil {
		device := q.Get("device_id")
		if f.Held[device] == nil {
			f.Held[device] = map[string]int{}
		}
		f.Held[device][*snap.ChannelID] = id
	}
	f.mu.Unlock()
	if !found {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, snap)
}

func (f *Server) serveSaveContent(w http.ResponseWriter, r *http.Request, id int) {
	f.mu.Lock()
	data, found := f.Saves[id]
	f.mu.Unlock()
	if !found {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}

func writeStatusJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (f *Server) servePush(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		http.Error(w, "bad body", http.StatusUnprocessableEntity)
		return
	}
	var m romm.Manifest
	if err := json.Unmarshal([]byte(r.FormValue("manifest")), &m); err != nil || m.Save == nil {
		http.Error(w, "bad manifest", http.StatusUnprocessableEntity)
		return
	}
	var part []byte
	var partName string
	if file, header, err := r.FormFile("save"); err == nil {
		part, err = io.ReadAll(file)
		file.Close()
		if err != nil {
			http.Error(w, "bad part", http.StatusUnprocessableEntity)
			return
		}
		partName = header.Filename
	}
	deviceID := r.URL.Query().Get("device_id")

	f.mu.Lock()
	defer f.mu.Unlock()

	if m.Save.CopyOf != 0 {
		data, ok := f.Saves[m.Save.CopyOf]
		if !ok {
			writeStatusJSON(w, http.StatusNotFound, map[string]string{"detail": "Save not found"})
			return
		}
		hashes, err := savesync.HashBlob(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			http.Error(w, "bad save", http.StatusInternalServerError)
			return
		}
		part = data
		partName = f.saveNames[m.Save.CopyOf]
		m.Save = &romm.ManifestSave{Hash: hashes.Content}
	}

	idx := -1
	for i, c := range f.Channels {
		if c.ID == m.ChannelID {
			idx = i
			break
		}
	}
	if idx < 0 && m.Label == "" {
		writeStatusJSON(w, http.StatusNotFound, map[string]string{"detail": "Channel not found"})
		return
	}
	var ch romm.Channel
	if idx >= 0 {
		ch = f.Channels[idx]
	}
	current := ch.Current

	if current != nil && !sameID(m.ExpectedCurrentID, current.ID) {
		branch := f.newSnapshot(m, deviceID, partName, part, romm.KindBranch, ch.ID, &current.ID)
		if branch == nil {
			writeStatusJSON(w, http.StatusBadRequest, map[string]any{"missing": []string{"save"}})
			return
		}
		writeStatusJSON(w, http.StatusConflict, map[string]any{"current": current, "branch": branch, "reason": romm.ReasonMoved})
		return
	}
	if current != nil && current.IsHardcore && !m.IsHardcore && !m.ApproveHardcoreDowngrade {
		writeStatusJSON(w, http.StatusConflict, map[string]any{"hardcore_downgrade": true})
		return
	}
	if current != nil && current.Save != nil && current.Save.ContentHash == m.Save.Hash && current.IsHardcore == m.IsHardcore {
		writeStatusJSON(w, http.StatusOK, current)
		return
	}
	var parent *int
	if current != nil {
		parent = &current.ID
	}
	snap := f.newSnapshot(m, deviceID, partName, part, romm.KindChannel, m.ChannelID, parent)
	if snap == nil {
		writeStatusJSON(w, http.StatusBadRequest, map[string]any{"missing": []string{"save"}})
		return
	}
	now := time.Now().UTC()
	if idx < 0 {
		rf := m.RomFileID
		ch = romm.Channel{ID: m.ChannelID, Label: m.Label, IsOwn: true, RomFileID: &rf, CreatedAt: now}
	}
	ch.IsHardcore = m.IsHardcore
	ch.UpdatedAt = now
	ch.CurrentSnapshotID = &snap.ID
	ch.Current = snap
	if idx < 0 {
		f.Channels = append(f.Channels, ch)
	} else {
		f.Channels[idx] = ch
	}
	writeStatusJSON(w, http.StatusCreated, snap)
}

func (f *Server) maxSnapshotID() int {
	top := 0
	for id := range f.snapshotsByID {
		top = max(top, id)
	}
	for _, c := range f.Channels {
		if c.Current != nil {
			top = max(top, c.Current.ID)
		}
	}
	return top
}

func (f *Server) maxSaveID() int {
	top := 0
	for id := range f.Saves {
		top = max(top, id)
	}
	for _, s := range f.snapshotsByID {
		if s.Save != nil {
			top = max(top, s.Save.ID)
		}
	}
	for _, c := range f.Channels {
		if c.Current != nil && c.Current.Save != nil {
			top = max(top, c.Current.Save.ID)
		}
	}
	return top
}

func sameID(expected *int, current int) bool {
	return expected != nil && *expected == current
}

func (f *Server) newSnapshot(m romm.Manifest, deviceID, partName string, part []byte, kind romm.SnapshotKind, channelID string, parent *int) *romm.Snapshot {
	var save romm.SnapshotSave
	if part != nil {
		hashes, err := savesync.HashBlob(bytes.NewReader(part), int64(len(part)))
		if err != nil {
			return nil
		}
		saveID := f.maxSaveID() + 1
		f.Saves[saveID] = part
		f.saveNames[saveID] = partName
		save = romm.SnapshotSave{ID: saveID, FileName: partName, FileSizeBytes: int64(len(part)), ContentHash: hashes.Content, IdentityHash: hashes.Identity}
	} else {
		found := false
		for id, data := range f.Saves {
			hashes, err := savesync.HashBlob(bytes.NewReader(data), int64(len(data)))
			if err == nil && hashes.Content == m.Save.Hash {
				save = romm.SnapshotSave{ID: id, FileName: f.saveNames[id], FileSizeBytes: int64(len(data)), ContentHash: hashes.Content, IdentityHash: hashes.Identity}
				found = true
				break
			}
		}
		if !found {
			return nil
		}
	}
	save.Shape = m.Save.Shape
	save.Format = m.Save.Format
	save.Emulator = m.Emulator
	save.Core = m.Core
	save.DownloadPath = fmt.Sprintf("/api/saves/%d/content?name=%s", save.ID, url.QueryEscape(save.FileName))
	snapshotID := f.maxSnapshotID() + 1
	snap := romm.Snapshot{
		ID:               snapshotID,
		Digest:           save.ContentHash,
		Kind:             kind,
		ParentSnapshotID: parent,
		ChannelID:        &channelID,
		Device:           &romm.SnapshotDevice{ID: &deviceID, IsOwn: true},
		IsHardcore:       m.IsHardcore,
		CreatedAt:        time.Now().UTC(),
		Save:             &save,
	}
	f.snapshotsByID[snap.ID] = snap
	return &snap
}
