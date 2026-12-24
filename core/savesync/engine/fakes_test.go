package engine

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/rommapp/grout/core/romm"
)

type collectResult struct {
	C   Collected
	Err error
}

type primaryResult struct {
	Path string
	Err  error
}

type restoreCall struct {
	Unit    []byte
	Request UnitRequest
}

type optionsCall struct {
	Emulator string
	Slug     string
	Read     map[string]string
}

type fakeUnits struct {
	mu          sync.Mutex
	Collects    map[string][]collectResult
	Restores    map[string][]collectResult
	Primaries   map[string]primaryResult
	OptionsOut  map[string]string
	OptionsErr  error
	Collected   []UnitRequest
	Restored    []restoreCall
	PrimaryReqs []UnitRequest
	OptionCalls []optionsCall
}

func newFakeUnits() *fakeUnits {
	return &fakeUnits{
		Collects:  map[string][]collectResult{},
		Restores:  map[string][]collectResult{},
		Primaries: map[string]primaryResult{},
	}
}

func (f *fakeUnits) script(root string, results ...collectResult) {
	f.Collects[root] = append(f.Collects[root], results...)
}

func (f *fakeUnits) scriptRestore(root string, results ...collectResult) {
	f.Restores[root] = append(f.Restores[root], results...)
}

func next(queue map[string][]collectResult, root string) collectResult {
	q := queue[root]
	if len(q) == 0 {
		return collectResult{}
	}
	r := q[0]
	if len(q) > 1 {
		queue[root] = q[1:]
	}
	return r
}

func (f *fakeUnits) Collect(r UnitRequest) (Collected, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Collected = append(f.Collected, r)
	res := next(f.Collects, r.Root)
	return res.C, res.Err
}

func (f *fakeUnits) Restore(unit []byte, r UnitRequest) (Collected, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Restored = append(f.Restored, restoreCall{Unit: unit, Request: r})
	res := next(f.Restores, r.Root)
	return res.C, res.Err
}

func (f *fakeUnits) Primary(r UnitRequest) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.PrimaryReqs = append(f.PrimaryReqs, r)
	p := f.Primaries[r.Root]
	return p.Path, p.Err
}

func (f *fakeUnits) Options(emulator, rommSlug string, read map[string]string) (map[string]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.OptionCalls = append(f.OptionCalls, optionsCall{Emulator: emulator, Slug: rommSlug, Read: read})
	return f.OptionsOut, f.OptionsErr
}

type pushResult struct {
	R   romm.PushResult
	Err error
}

type partCall struct {
	Name     string
	FileName string
	Body     []byte
}

type pushCall struct {
	DeviceID string
	Manifest romm.Manifest
	FileName string
	Body     []byte
	Parts    []partCall
}

type fakeServer struct {
	mu            sync.Mutex
	Channel       []romm.Channel
	ChannelsSeq   [][]romm.Channel
	ChannelsErr   error
	Snapshots     map[int]romm.Snapshot
	HoldErr       error
	Pushes        []pushResult
	Bodies        map[int][]byte
	DownloadErr   error
	Block         bool
	OnHold        func()
	ChannelCalls  [][]int
	PushCalls     []pushCall
	HoldCalls     []int
	DownloadCalls []romm.SnapshotSave
	SaveList      []romm.Save
	SavesErr      error
	SavesCalls    [][]int
	SnapshotCalls []int
	SnapshotErr   error
	StateBodies   map[int][]byte
	ShotBodies    map[int][]byte
	StateCalls    []int
	ShotCalls     []int
}

func newFakeServer() *fakeServer {
	return &fakeServer{
		Snapshots:   map[int]romm.Snapshot{},
		Bodies:      map[int][]byte{},
		StateBodies: map[int][]byte{},
		ShotBodies:  map[int][]byte{},
	}
}

func (s *fakeServer) Channels(ctx context.Context, deviceID string, romFileIDs []int) ([]romm.Channel, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ChannelCalls = append(s.ChannelCalls, append([]int(nil), romFileIDs...))
	if s.ChannelsErr != nil {
		return nil, s.ChannelsErr
	}
	source := s.Channel
	if len(s.ChannelsSeq) > 0 {
		source = s.ChannelsSeq[0]
		if len(s.ChannelsSeq) > 1 {
			s.ChannelsSeq = s.ChannelsSeq[1:]
		}
	}
	var out []romm.Channel
	for _, c := range source {
		if c.RomFileID == nil {
			continue
		}
		for _, id := range romFileIDs {
			if *c.RomFileID == id {
				out = append(out, c)
				break
			}
		}
	}
	return out, nil
}

func (s *fakeServer) Push(ctx context.Context, deviceID string, m romm.Manifest, parts []romm.PushPart) (romm.PushResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	call := pushCall{DeviceID: deviceID, Manifest: m}
	for _, part := range parts {
		if part.Name != "save" && !strings.HasPrefix(part.Name, "state:") {
			return romm.PushResult{}, fmt.Errorf("fake server: unexpected part %q", part.Name)
		}
		rc, err := part.Open()
		if err != nil {
			return romm.PushResult{}, err
		}
		body, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return romm.PushResult{}, err
		}
		call.Parts = append(call.Parts, partCall{Name: part.Name, FileName: part.FileName, Body: body})
		if part.Name == "save" {
			call.FileName = part.FileName
			call.Body = body
		}
	}
	s.PushCalls = append(s.PushCalls, call)
	if len(s.Pushes) == 0 {
		return romm.PushResult{}, fmt.Errorf("fake server: no push scripted")
	}
	r := s.Pushes[0]
	if len(s.Pushes) > 1 {
		s.Pushes = s.Pushes[1:]
	}
	return r.R, r.Err
}

func (s *fakeServer) Hold(ctx context.Context, deviceID string, snapshotID int) (romm.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.HoldCalls = append(s.HoldCalls, snapshotID)
	if s.OnHold != nil {
		s.OnHold()
	}
	if s.HoldErr != nil {
		return romm.Snapshot{}, s.HoldErr
	}
	snap, ok := s.Snapshots[snapshotID]
	if !ok {
		return romm.Snapshot{}, fmt.Errorf("fake server: no snapshot %d", snapshotID)
	}
	return snap, nil
}

func (s *fakeServer) DownloadSave(ctx context.Context, sv romm.SnapshotSave) (*romm.Body, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.DownloadCalls = append(s.DownloadCalls, sv)
	if s.DownloadErr != nil {
		return nil, s.DownloadErr
	}
	if s.Block {
		return &romm.Body{ReadCloser: blockedBody{ctx: ctx}}, nil
	}
	b, ok := s.Bodies[sv.ID]
	if !ok {
		return nil, fmt.Errorf("fake server: no body for save %d", sv.ID)
	}
	return &romm.Body{ReadCloser: io.NopCloser(bytes.NewReader(b)), Size: int64(len(b))}, nil
}

type blockedBody struct{ ctx context.Context }

func (b blockedBody) Read([]byte) (int, error) {
	<-b.ctx.Done()
	return 0, b.ctx.Err()
}

func (b blockedBody) Close() error { return nil }

func (s *fakeServer) Saves(ctx context.Context, romIDs []int) ([]romm.Save, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.SavesCalls = append(s.SavesCalls, append([]int(nil), romIDs...))
	if s.SavesErr != nil {
		return nil, s.SavesErr
	}
	var out []romm.Save
	for _, sv := range s.SaveList {
		for _, id := range romIDs {
			if sv.RomID == id {
				out = append(out, sv)
				break
			}
		}
	}
	return out, nil
}

func (s *fakeServer) Snapshot(ctx context.Context, snapshotID int) (romm.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.SnapshotCalls = append(s.SnapshotCalls, snapshotID)
	if s.SnapshotErr != nil {
		return romm.Snapshot{}, s.SnapshotErr
	}
	snap, ok := s.Snapshots[snapshotID]
	if !ok {
		return romm.Snapshot{}, fmt.Errorf("fake server: no snapshot %d", snapshotID)
	}
	return snap, nil
}

func (s *fakeServer) DownloadState(ctx context.Context, st romm.SnapshotState) (*romm.Body, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.StateCalls = append(s.StateCalls, st.ID)
	b, ok := s.StateBodies[st.ID]
	if !ok {
		return nil, fmt.Errorf("fake server: no body for state %d", st.ID)
	}
	return &romm.Body{ReadCloser: io.NopCloser(bytes.NewReader(b)), Size: int64(len(b))}, nil
}

func (s *fakeServer) DownloadScreenshot(ctx context.Context, r romm.ScreenshotRef) (*romm.Body, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ShotCalls = append(s.ShotCalls, r.ID)
	b, ok := s.ShotBodies[r.ID]
	if !ok {
		return nil, fmt.Errorf("fake server: no body for screenshot %d", r.ID)
	}
	return &romm.Body{ReadCloser: io.NopCloser(bytes.NewReader(b)), Size: int64(len(b))}, nil
}
