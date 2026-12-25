package fakeromm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"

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

type InstallReport struct {
	RequestID string
	Status    romm.InstallStatus
	Reason    string
}

type installEntry struct {
	deviceID string
	request  romm.InstallRequest
}

type Collection struct {
	ID        string
	Name      string
	RomIDs    []int
	UpdatedAt time.Time
}

const (
	savePart           = "save"
	saveScreenshotPart = "save_screenshot"
	screenshotSuffix   = ":screenshot"
)

var statePartPattern = regexp.MustCompile(`^state:([^:]+):([^:]+)$`)

type stateBank = map[string]map[string]string

type uploadedPart struct {
	fileName string
	data     []byte
}

type stateRecord struct {
	state romm.SnapshotState
	data  []byte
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
	states          map[int]stateRecord
	screenshots     map[int][]byte
	contentDelay    time.Duration
	declaredLength  map[int]int
	stalls          map[int]chan struct{}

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

	installs         []installEntry
	installReports   []InstallReport
	installsDisabled bool
	capabilities     map[string]map[string]bool

	tokenDevices map[string]string
	sockets      map[*fakeSocket]struct{}
	pingInterval time.Duration
	pingTimeout  time.Duration
	noSocketAck  bool
	pongs        int
}

type fakeSocket struct {
	conn     *websocket.Conn
	deviceID string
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
		states:        map[int]stateRecord{},
		screenshots:   map[int][]byte{},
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
		capabilities:  map[string]map[string]bool{},
		tokenDevices:  map[string]string{},
		sockets:       map[*fakeSocket]struct{}{},
		pingInterval:  25 * time.Second,
		pingTimeout:   60 * time.Second,
	}
	f.srv = listen(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	t.Cleanup(f.DropSockets)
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

func (f *Server) StallContent(romID int) func() {
	ch := make(chan struct{})
	f.Mutate(func() {
		if f.stalls == nil {
			f.stalls = map[int]chan struct{}{}
		}
		f.stalls[romID] = ch
	})
	var once sync.Once
	return func() { once.Do(func() { close(ch) }) }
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
	if r.URL.Path == "/ws/socket.io/" {
		f.serveSocket(w, r)
		return
	}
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
	if rest, ok := strings.CutPrefix(r.URL.Path, "/api/devices/"); ok {
		if id, leaf, ok := strings.Cut(rest, "/installs/"); ok {
			f.serveInstalls(w, r, id, leaf)
			return
		}
		switch r.Method {
		case http.MethodPut:
			f.serveDeviceUpdate(w, r, rest)
			return
		case http.MethodGet:
			f.serveDevice(w, rest)
			return
		}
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
	if id, ok := splitDownloadPath(r.URL.Path, "/api/saves/"); ok {
		f.serveSaveContent(w, r, id)
		return
	}
	if id, ok := splitDownloadPath(r.URL.Path, "/api/states/"); ok {
		f.serveStateContent(w, r, id)
		return
	}
	if id, ok := splitDownloadPath(r.URL.Path, "/api/screenshots/"); ok {
		f.serveScreenshotContent(w, r, id)
		return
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
	if reply.State == "" && reply.Token.AccessToken != "" && reply.Token.DeviceID != "" {
		f.tokenDevices[reply.Token.AccessToken] = reply.Token.DeviceID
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
	if ok && status == 0 && tok.RawToken != "" && tok.DeviceID != "" {
		f.tokenDevices[tok.RawToken] = tok.DeviceID
	}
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
	if caps, ok := body["capabilities"].(map[string]any); ok {
		stored := map[string]bool{}
		for name, v := range caps {
			stored[name], _ = v.(bool)
		}
		f.capabilities[id] = stored
	}
	f.mu.Unlock()
	writeJSON(w, map[string]any{"device_id": id})
}

func (f *Server) QueueInstall(deviceID string, romID int, fileIDs []int) string {
	id := f.queueInstall(deviceID, romID, fileIDs)
	f.emitInstall(romm.SocketInstallQueued, deviceID, id, romID)
	return id
}

func (f *Server) queueInstall(deviceID string, romID int, fileIDs []int) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	at := f.Clock
	if at.IsZero() {
		at = time.Now().UTC()
	}
	id := fmt.Sprintf("install-%d", len(f.installs)+1)
	f.installs = append(f.installs, installEntry{deviceID: deviceID, request: romm.InstallRequest{
		ID:        id,
		RomID:     romID,
		FileIDs:   slices.Clone(fileIDs),
		Status:    romm.InstallPending,
		CreatedAt: at,
	}})
	return id
}

func (f *Server) CancelInstall(id string) {
	var cancelled *installEntry
	f.Mutate(func() {
		if e := f.installByID(id); e != nil && liveInstall(e.request.Status) {
			e.request.Status = romm.InstallCancelled
			cancelled = &installEntry{deviceID: e.deviceID, request: e.request}
		}
	})
	if cancelled != nil {
		f.emitInstall(romm.SocketInstallCancelled, cancelled.deviceID, id, cancelled.request.RomID)
	}
}

func (f *Server) Installs(deviceID string) []romm.InstallRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []romm.InstallRequest
	for _, e := range f.installs {
		if e.deviceID == deviceID {
			out = append(out, e.request)
		}
	}
	return out
}

func (f *Server) Reports() []InstallReport {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]InstallReport(nil), f.installReports...)
}

func (f *Server) SetInstallsEnabled(enabled bool) {
	f.Mutate(func() { f.installsDisabled = !enabled })
}

func (f *Server) SetDeviceCapabilities(id string, caps map[string]bool) {
	f.Mutate(func() { f.capabilities[id] = maps.Clone(caps) })
}

func (f *Server) DeviceCapabilities(id string) map[string]bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return maps.Clone(f.capabilities[id])
}

func (f *Server) serveDevice(w http.ResponseWriter, id string) {
	writeJSON(w, romm.Device{ID: id, Capabilities: f.DeviceCapabilities(id)})
}

func liveInstall(s romm.InstallStatus) bool {
	return s == romm.InstallPending || s == romm.InstallTaken
}

func (f *Server) installByID(id string) *installEntry {
	for i := range f.installs {
		if f.installs[i].request.ID == id {
			return &f.installs[i]
		}
	}
	return nil
}

func (f *Server) serveInstalls(w http.ResponseWriter, r *http.Request, deviceID, leaf string) {
	f.mu.Lock()
	disabled := f.installsDisabled
	f.mu.Unlock()
	switch {
	case disabled:
		http.NotFound(w, r)
	case leaf == "claim" && r.Method == http.MethodPost:
		f.serveClaim(w, deviceID)
	case r.Method == http.MethodPut:
		f.serveReport(w, r, deviceID, leaf)
	default:
		http.NotFound(w, r)
	}
}

func (f *Server) serveClaim(w http.ResponseWriter, deviceID string) {
	f.mu.Lock()
	out := []romm.InstallRequest{}
	for i := range f.installs {
		e := &f.installs[i]
		if e.deviceID != deviceID || !liveInstall(e.request.Status) {
			continue
		}
		e.request.Status = romm.InstallTaken
		out = append(out, e.request)
	}
	f.mu.Unlock()
	writeJSON(w, out)
}

func (f *Server) serveReport(w http.ResponseWriter, r *http.Request, deviceID, id string) {
	var body struct {
		Status romm.InstallStatus `json:"status"`
		Reason string             `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "bad body", http.StatusUnprocessableEntity)
		return
	}
	switch body.Status {
	case romm.InstallDone, romm.InstallAlreadyInstalled, romm.InstallFailed:
	default:
		http.Error(w, "bad status", http.StatusUnprocessableEntity)
		return
	}
	if utf8.RuneCountInString(body.Reason) > 500 {
		http.Error(w, "reason too long", http.StatusUnprocessableEntity)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	e := f.installByID(id)
	if e == nil || e.deviceID != deviceID || !liveInstall(e.request.Status) {
		http.NotFound(w, r)
		return
	}
	if e.request.Status != romm.InstallTaken {
		http.Error(w, "not claimed", http.StatusConflict)
		return
	}
	e.request.Status = body.Status
	f.installReports = append(f.installReports, InstallReport{RequestID: id, Status: body.Status, Reason: body.Reason})
	writeJSON(w, e.request)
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
	stall := f.stalls[id]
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
	if stall != nil && !firmware {
		if fl, ok := w.(http.Flusher); ok {
			fl.Flush()
		}
		select {
		case <-stall:
		case <-r.Context().Done():
		}
	}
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

func (f *Server) lookupSnapshot(id int) (romm.Snapshot, bool) {
	if snap, ok := f.snapshotsByID[id]; ok {
		return snap, true
	}
	for _, c := range f.Channels {
		if c.Current != nil && c.Current.ID == id {
			return *c.Current, true
		}
	}
	return romm.Snapshot{}, false
}

func (f *Server) serveSnapshot(w http.ResponseWriter, r *http.Request, id int) {
	q := r.URL.Query()
	device := q.Get("device_id")
	hold := q.Get("hold") == "true"
	if hold && device == "" {
		writeStatusJSON(w, http.StatusBadRequest, map[string]string{"detail": "A device is required"})
		return
	}
	f.mu.Lock()
	snap, found := f.lookupSnapshot(id)
	if found && hold && snap.ChannelID != nil {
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

func splitDownloadPath(path, prefix string) (int, bool) {
	rest, ok := strings.CutPrefix(path, prefix)
	if !ok {
		return 0, false
	}
	idPart, tail, _ := strings.Cut(rest, "/")
	if tail != "content" {
		return 0, false
	}
	id, err := strconv.Atoi(idPart)
	return id, err == nil
}

func serveBytes(w http.ResponseWriter, r *http.Request, data []byte, found bool) {
	if !found {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}

func (f *Server) serveSaveContent(w http.ResponseWriter, r *http.Request, id int) {
	f.mu.Lock()
	data, found := f.Saves[id]
	f.mu.Unlock()
	serveBytes(w, r, data, found)
}

func (f *Server) serveStateContent(w http.ResponseWriter, r *http.Request, id int) {
	f.mu.Lock()
	record, found := f.states[id]
	f.mu.Unlock()
	serveBytes(w, r, record.data, found)
}

func (f *Server) serveScreenshotContent(w http.ResponseWriter, r *http.Request, id int) {
	f.mu.Lock()
	data, found := f.screenshots[id]
	f.mu.Unlock()
	serveBytes(w, r, data, found)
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
	raw := []byte(r.FormValue("manifest"))
	var m romm.Manifest
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil || json.Unmarshal(raw, &fields) != nil {
		http.Error(w, "bad manifest", http.StatusUnprocessableEntity)
		return
	}
	_, saveSent := fields[savePart]
	parts, unknown, err := readPushParts(r.MultipartForm)
	if err != nil {
		http.Error(w, "bad part", http.StatusUnprocessableEntity)
		return
	}
	if unknown != "" {
		writeStatusJSON(w, http.StatusBadRequest, map[string]string{"detail": "Unknown part " + unknown})
		return
	}
	deviceID := r.URL.Query().Get("device_id")

	f.mu.Lock()
	defer f.mu.Unlock()

	if m.Save != nil && m.Save.CopyOf != 0 {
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
		parts[savePart] = uploadedPart{fileName: f.saveNames[m.Save.CopyOf], data: data}
		m.Save = &romm.ManifestSave{Hash: hashes.Content}
	}

	idx := f.channelIndex(m.ChannelID)
	if idx < 0 && m.Label == "" {
		writeStatusJSON(w, http.StatusNotFound, map[string]string{"detail": "Channel not found"})
		return
	}
	var ch romm.Channel
	if idx >= 0 {
		ch = f.Channels[idx]
	}
	current := ch.Current

	var parent *romm.Snapshot
	namedParent := m.ExpectedCurrentID
	if m.ParentSnapshotID != nil {
		namedParent = m.ParentSnapshotID
	}
	if namedParent != nil {
		snap, ok := f.lookupSnapshot(*namedParent)
		if !ok {
			writeStatusJSON(w, http.StatusNotFound, map[string]string{"detail": "Parent snapshot not found"})
			return
		}
		parent = &snap
	}
	save, bank := resolve(m, saveSent, parent)
	digest := snapshotDigest(save, bank)

	if current != nil && current.IsHardcore == m.IsHardcore && snapshotDigest(contentOf(current)) == digest {
		f.attachScreenshots(parts, bank, f.heldStates(current))
		writeStatusJSON(w, http.StatusOK, f.currentOf(idx))
		return
	}

	held := f.heldStates(parent)
	missing := []string{}
	if save != nil {
		if _, sent := parts[savePart]; !sent {
			if _, ok := f.heldSave(save.Hash, parent); !ok {
				missing = append(missing, savePart)
			}
		}
	}
	uploaded := map[string]string{}
	for core, slot := range bankSlots(bank) {
		name := romm.StatePartName(core, slot)
		hash := bank[core][slot]
		if _, sent := parts[name]; sent && uploaded[hash] == "" {
			uploaded[hash] = name
		}
	}
	for core, slot := range bankSlots(bank) {
		hash := bank[core][slot]
		if _, ok := held[hash]; !ok && uploaded[hash] == "" {
			missing = append(missing, romm.StatePartName(core, slot))
		}
	}
	if len(missing) > 0 {
		writeStatusJSON(w, http.StatusBadRequest, map[string]any{"missing": missing})
		return
	}
	for hash, name := range uploaded {
		if _, ok := held[hash]; ok {
			continue
		}
		if sent, err := contentHash(parts[name].data); err != nil || sent != hash {
			writeHashMismatch(w, name)
			return
		}
	}

	if part, sent := parts[savePart]; sent && saveSent && save != nil {
		if got, err := contentHash(part.data); err != nil || got != save.Hash {
			writeHashMismatch(w, savePart)
			return
		}
	}

	moved := current != nil && !sameID(m.ExpectedCurrentID, current.ID)
	if !moved && current != nil && current.IsHardcore && !m.IsHardcore && !m.ApproveHardcoreDowngrade {
		writeStatusJSON(w, http.StatusConflict, map[string]any{"hardcore_downgrade": true})
		return
	}

	kind, channelID := romm.KindChannel, m.ChannelID
	var parentID *int
	if parent != nil {
		parentID = &parent.ID
	}
	if moved {
		kind, channelID = romm.KindBranch, ch.ID
	}
	snapshotSave, err := f.storeSave(m, saveSent, save, parts, parent)
	if err != nil {
		http.Error(w, "bad save", http.StatusUnprocessableEntity)
		return
	}
	states := f.storeStates(m, bank, uploaded, parts, held)
	snap := romm.Snapshot{
		ID:               f.maxSnapshotID() + 1,
		Digest:           digest,
		Kind:             kind,
		ParentSnapshotID: parentID,
		ChannelID:        &channelID,
		Device:           &romm.SnapshotDevice{ID: &deviceID, IsOwn: true},
		IsHardcore:       m.IsHardcore,
		CreatedAt:        time.Now().UTC(),
		Save:             snapshotSave,
		States:           states,
	}
	f.snapshotsByID[snap.ID] = snap
	f.attachScreenshots(parts, bank, f.heldStates(&snap))
	snap = f.snapshotsByID[snap.ID]

	if moved {
		writeStatusJSON(w, http.StatusConflict, map[string]any{"current": f.currentOf(idx), "branch": snap, "reason": romm.ReasonMoved})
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
	ch.Current = &snap
	if idx < 0 {
		f.Channels = append(f.Channels, ch)
	} else {
		f.Channels[idx] = ch
	}
	writeStatusJSON(w, http.StatusCreated, snap)
}

func writeHashMismatch(w http.ResponseWriter, part string) {
	writeStatusJSON(w, http.StatusUnprocessableEntity, map[string]any{"detail": map[string]string{"manifest": part + " does not hash to the manifest's value"}})
}

func readPushParts(form *multipart.Form) (map[string]uploadedPart, string, error) {
	parts := map[string]uploadedPart{}
	for _, name := range slices.Sorted(maps.Keys(form.File)) {
		base := strings.TrimSuffix(name, screenshotSuffix)
		if name != savePart && name != saveScreenshotPart && !statePartPattern.MatchString(base) {
			return nil, name, nil
		}
		header := form.File[name][0]
		file, err := header.Open()
		if err != nil {
			return nil, "", err
		}
		data, err := io.ReadAll(file)
		file.Close()
		if err != nil {
			return nil, "", err
		}
		parts[name] = uploadedPart{fileName: header.Filename, data: data}
	}
	return parts, "", nil
}

func (f *Server) channelIndex(id string) int {
	return slices.IndexFunc(f.Channels, func(c romm.Channel) bool { return c.ID == id })
}

func (f *Server) currentOf(idx int) *romm.Snapshot {
	if idx < 0 {
		return nil
	}
	return f.Channels[idx].Current
}

func contentOf(s *romm.Snapshot) (*romm.ManifestSave, stateBank) {
	var save *romm.ManifestSave
	if s.Save != nil {
		save = &romm.ManifestSave{Hash: s.Save.ContentHash, Shape: s.Save.Shape, Format: s.Save.Format}
	}
	bank := stateBank{}
	for core, slots := range s.States {
		bank[core] = map[string]string{}
		for slot, state := range slots {
			bank[core][slot] = state.ContentHash
		}
	}
	return save, bank
}

func resolve(m romm.Manifest, saveSent bool, parent *romm.Snapshot) (*romm.ManifestSave, stateBank) {
	var parentSave *romm.ManifestSave
	bank := stateBank{}
	if parent != nil {
		parentSave, bank = contentOf(parent)
	}
	save := m.Save
	if !saveSent {
		save = parentSave
	}
	if m.IsHardcore {
		return save, stateBank{}
	}
	for core, slots := range m.States {
		if len(slots) > 0 {
			bank[core] = maps.Clone(slots)
		} else {
			delete(bank, core)
		}
	}
	return save, bank
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func snapshotDigest(save *romm.ManifestSave, bank stateBank) string {
	states := stateBank{}
	for core, slots := range bank {
		if len(slots) > 0 {
			states[core] = slots
		}
	}
	document := map[string]any{"save": nil, "states": states}
	if save != nil {
		document["save"] = map[string]any{"hash": save.Hash, "shape": nullable(string(save.Shape)), "format": nullable(string(save.Format))}
	}
	canonical, _ := json.Marshal(document)
	sum := sha256.Sum256(canonical)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func bankSlots(bank stateBank) func(func(string, string) bool) {
	return func(yield func(string, string) bool) {
		for _, core := range slices.Sorted(maps.Keys(bank)) {
			for _, slot := range slices.Sorted(maps.Keys(bank[core])) {
				if !yield(core, slot) {
					return
				}
			}
		}
	}
}

func contentHash(data []byte) (string, error) {
	hashes, err := savesync.HashBlob(bytes.NewReader(data), int64(len(data)))
	return hashes.Content, err
}

func (f *Server) heldSave(hash string, parent *romm.Snapshot) (romm.SnapshotSave, bool) {
	if parent != nil && parent.Save != nil && parent.Save.ContentHash == hash {
		return *parent.Save, true
	}
	for id, data := range f.Saves {
		hashes, err := savesync.HashBlob(bytes.NewReader(data), int64(len(data)))
		if err == nil && hashes.Content == hash {
			return romm.SnapshotSave{ID: id, FileName: f.saveNames[id], FileSizeBytes: int64(len(data)), ContentHash: hashes.Content, IdentityHash: hashes.Identity}, true
		}
	}
	return romm.SnapshotSave{}, false
}

func (f *Server) heldStates(snap *romm.Snapshot) map[string]romm.SnapshotState {
	out := map[string]romm.SnapshotState{}
	for _, id := range slices.Sorted(maps.Keys(f.states)) {
		state := f.states[id].state
		if _, ok := out[state.ContentHash]; !ok {
			out[state.ContentHash] = state
		}
	}
	if snap != nil {
		for _, slots := range snap.States {
			for _, state := range slots {
				out[state.ContentHash] = state
			}
		}
	}
	return out
}

func (f *Server) storeSave(m romm.Manifest, saveSent bool, entry *romm.ManifestSave, parts map[string]uploadedPart, parent *romm.Snapshot) (*romm.SnapshotSave, error) {
	if entry == nil {
		return nil, nil
	}
	var save romm.SnapshotSave
	if part, sent := parts[savePart]; sent && saveSent {
		hashes, err := savesync.HashBlob(bytes.NewReader(part.data), int64(len(part.data)))
		if err != nil {
			return nil, err
		}
		id := f.maxSaveID() + 1
		f.Saves[id] = part.data
		f.saveNames[id] = part.fileName
		save = romm.SnapshotSave{ID: id, FileName: part.fileName, FileSizeBytes: int64(len(part.data)), ContentHash: hashes.Content, IdentityHash: hashes.Identity, EmulatorVersion: m.EmulatorVersion, CoreVersion: m.CoreVersion}
	} else {
		held, ok := f.heldSave(entry.Hash, parent)
		if !ok {
			return nil, fmt.Errorf("no save holds %s", entry.Hash)
		}
		save = held
	}
	if saveSent {
		save.Shape = entry.Shape
		save.Format = entry.Format
		save.Emulator = m.Emulator
		save.Core = m.Core
		save.DownloadPath = fmt.Sprintf("/api/saves/%d/content?name=%s", save.ID, url.QueryEscape(save.FileName))
	}
	return &save, nil
}

func (f *Server) storeState(fileName string, data []byte, hash string) romm.SnapshotState {
	id := f.maxStateID() + 1
	state := romm.SnapshotState{
		ID:            id,
		FileName:      fileName,
		FileSizeBytes: int64(len(data)),
		ContentHash:   hash,
		DownloadPath:  fmt.Sprintf("/api/states/%d/content?name=%s", id, url.QueryEscape(fileName)),
	}
	f.states[id] = stateRecord{state: state, data: data}
	return state
}

func (f *Server) storeStates(m romm.Manifest, bank stateBank, uploaded map[string]string, parts map[string]uploadedPart, held map[string]romm.SnapshotState) map[string]map[string]romm.SnapshotState {
	out := map[string]map[string]romm.SnapshotState{}
	for core, slot := range bankSlots(bank) {
		hash := bank[core][slot]
		state, ok := held[hash]
		if !ok {
			name := uploaded[hash]
			state = f.storeState(parts[name].fileName, parts[name].data, hash)
			state.EmulatorVersion = m.EmulatorVersion
			if strings.EqualFold(m.Core, statePartPattern.FindStringSubmatch(name)[1]) {
				state.CoreVersion = m.CoreVersion
			}
			f.states[state.ID] = stateRecord{state: state, data: parts[name].data}
			held[hash] = state
		}
		if out[core] == nil {
			out[core] = map[string]romm.SnapshotState{}
		}
		out[core][slot] = state
	}
	return out
}

func (f *Server) attachScreenshots(parts map[string]uploadedPart, bank stateBank, held map[string]romm.SnapshotState) {
	for core, slot := range bankSlots(bank) {
		part, sent := parts[romm.ScreenshotPartName(core, slot)]
		state, ok := held[bank[core][slot]]
		if !sent || !ok || state.Screenshot != nil {
			continue
		}
		id := len(f.screenshots) + 1
		f.screenshots[id] = part.data
		state.Screenshot = &romm.ScreenshotRef{ID: id, DownloadPath: fmt.Sprintf("/api/screenshots/%d/content", id)}
		held[state.ContentHash] = state
		f.setScreenshot(state.ID, state.Screenshot)
	}
}

func (f *Server) setScreenshot(stateID int, ref *romm.ScreenshotRef) {
	if record, ok := f.states[stateID]; ok {
		record.state.Screenshot = ref
		f.states[stateID] = record
	}
	with := func(states map[string]map[string]romm.SnapshotState) map[string]map[string]romm.SnapshotState {
		out := map[string]map[string]romm.SnapshotState{}
		for core, slots := range states {
			out[core] = maps.Clone(slots)
			for slot, state := range out[core] {
				if state.ID == stateID {
					state.Screenshot = ref
					out[core][slot] = state
				}
			}
		}
		return out
	}
	for id, snap := range f.snapshotsByID {
		snap.States = with(snap.States)
		f.snapshotsByID[id] = snap
	}
	for i, c := range f.Channels {
		if c.Current != nil {
			snap := *c.Current
			snap.States = with(snap.States)
			f.Channels[i].Current = &snap
		}
	}
}

func (f *Server) SeedStates(channelID string, core string, bank map[string][]byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	idx := f.channelIndex(channelID)
	if idx < 0 {
		panic("fakeromm: no channel " + channelID)
	}
	var snap romm.Snapshot
	if current := f.Channels[idx].Current; current != nil {
		old, _ := f.lookupSnapshot(current.ID)
		f.snapshotsByID[old.ID] = old
		snap = old
		snap.ID = f.maxSnapshotID() + 1
		snap.ParentSnapshotID = &old.ID
		snap.CreatedAt = time.Now().UTC()
	} else {
		snap = romm.Snapshot{ID: f.maxSnapshotID() + 1, Kind: romm.KindChannel, ChannelID: &channelID, CreatedAt: time.Now().UTC()}
	}
	states := maps.Clone(snap.States)
	if states == nil {
		states = map[string]map[string]romm.SnapshotState{}
	}
	delete(states, core)
	held := f.heldStates(nil)
	for _, slot := range slices.Sorted(maps.Keys(bank)) {
		hash, err := contentHash(bank[slot])
		if err != nil {
			panic("fakeromm: " + err.Error())
		}
		state, ok := held[hash]
		if !ok {
			state = f.storeState(slot+".state", bank[slot], hash)
			held[hash] = state
		}
		if states[core] == nil {
			states[core] = map[string]romm.SnapshotState{}
		}
		states[core][slot] = state
	}
	snap.States = states
	snap.Digest = snapshotDigest(contentOf(&snap))
	f.snapshotsByID[snap.ID] = snap
	f.Channels[idx].CurrentSnapshotID = &snap.ID
	f.Channels[idx].Current = &snap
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

func (f *Server) maxStateID() int {
	top := 0
	for id := range f.states {
		top = max(top, id)
	}
	snaps := slices.Collect(maps.Values(f.snapshotsByID))
	for _, c := range f.Channels {
		if c.Current != nil {
			snaps = append(snaps, *c.Current)
		}
	}
	for _, snap := range snaps {
		for _, slots := range snap.States {
			for _, state := range slots {
				top = max(top, state.ID)
			}
		}
	}
	return top
}

func sameID(expected *int, current int) bool {
	return expected != nil && *expected == current
}

func (f *Server) BindToken(token, deviceID string) {
	f.Mutate(func() { f.tokenDevices[token] = deviceID })
}

func (f *Server) SetPingInterval(d time.Duration) {
	f.Mutate(func() { f.pingInterval = d })
}

func (f *Server) SetPingTimeout(d time.Duration) {
	f.Mutate(func() { f.pingTimeout = d })
}

func (f *Server) SetSocketAck(ack bool) {
	f.Mutate(func() { f.noSocketAck = !ack })
}

func (f *Server) SocketPongs() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pongs
}

func (f *Server) DropSockets() {
	f.mu.Lock()
	socks := slices.Collect(maps.Keys(f.sockets))
	clear(f.sockets)
	f.mu.Unlock()
	for _, s := range socks {
		_ = s.conn.CloseNow()
	}
}

func (f *Server) emitInstall(kind romm.SocketEventKind, deviceID, id string, romID int) {
	payload, _ := json.Marshal([]any{kind, map[string]any{"id": id, "rom_id": romID}})
	frame := []byte("42/devices," + string(payload))
	f.mu.Lock()
	var targets []*fakeSocket
	for s := range f.sockets {
		if s.deviceID == deviceID {
			targets = append(targets, s)
		}
	}
	f.mu.Unlock()
	for _, s := range targets {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		_ = s.conn.Write(ctx, websocket.MessageText, frame)
		cancel()
	}
}

func (f *Server) serveSocket(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	unauthorized := f.unauthorized
	interval := f.pingInterval
	timeout := f.pingTimeout
	f.mu.Unlock()
	if unauthorized {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	sock := &fakeSocket{conn: conn}
	defer f.Mutate(func() { delete(f.sockets, sock) })
	open := fmt.Sprintf(`0{"sid":"x","pingInterval":%d,"pingTimeout":%d}`, interval.Milliseconds(), timeout.Milliseconds())
	if conn.Write(ctx, websocket.MessageText, []byte(open)) != nil {
		return
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if conn.Write(ctx, websocket.MessageText, []byte("2")) != nil {
					return
				}
			}
		}
	}()
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		text := string(data)
		if text == "3" {
			f.Mutate(func() { f.pongs++ })
			continue
		}
		body, ok := strings.CutPrefix(text, "40/devices,")
		if !ok {
			continue
		}
		var auth struct {
			Token string `json:"token"`
		}
		_ = json.Unmarshal([]byte(body), &auth)
		f.mu.Lock()
		deviceID, bound := f.tokenDevices[auth.Token]
		refusal := ""
		switch {
		case f.installsDisabled:
			refusal = "disabled"
		case !bound || f.rejected["Bearer "+auth.Token]:
			refusal = "unauthorized"
		}
		noAck := f.noSocketAck
		if refusal == "" && !noAck {
			sock.deviceID = deviceID
			f.sockets[sock] = struct{}{}
		}
		f.mu.Unlock()
		if refusal != "" {
			_ = conn.Write(ctx, websocket.MessageText, []byte(`44/devices,{"message":"`+refusal+`"}`))
			return
		}
		if noAck {
			continue
		}
		if conn.Write(ctx, websocket.MessageText, []byte(`40/devices,{"sid":"y"}`)) != nil {
			return
		}
	}
}
