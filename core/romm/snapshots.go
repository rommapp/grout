package romm

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"
	"time"
)

type SaveShape string

const (
	ShapeSingle SaveShape = "SINGLE"
	ShapeMulti  SaveShape = "MULTI"
	ShapeFolder SaveShape = "FOLDER"
)

func SaveShapes() []SaveShape {
	return []SaveShape{ShapeSingle, ShapeMulti, ShapeFolder}
}

type SaveFormat string

const (
	FormatNative  SaveFormat = "native"
	FormatNeutral SaveFormat = "neutral"
)

func SaveFormats() []SaveFormat {
	return []SaveFormat{FormatNative, FormatNeutral}
}

type SnapshotKind string

const (
	KindChannel  SnapshotKind = "channel"
	KindArchival SnapshotKind = "archival"
	KindBranch   SnapshotKind = "branch"
)

func SnapshotKinds() []SnapshotKind {
	return []SnapshotKind{KindChannel, KindArchival, KindBranch}
}

type ConflictReason string

const (
	ReasonMoved          ConflictReason = "moved"
	ReasonMovedFromOlder ConflictReason = "moved_from_older"
)

func ConflictReasons() []ConflictReason {
	return []ConflictReason{ReasonMoved, ReasonMovedFromOlder}
}

type SnapshotDevice struct {
	ID     *string `json:"id"`
	Name   *string `json:"name"`
	Client *string `json:"client"`
	IsOwn  bool    `json:"is_own"`
}

type ScreenshotRef struct {
	ID           int    `json:"id"`
	DownloadPath string `json:"download_path"`
}

type HeldBy struct {
	Device   SnapshotDevice `json:"device"`
	SyncedAt time.Time      `json:"synced_at"`
}

type SnapshotSave struct {
	ID            int        `json:"id"`
	FileName      string     `json:"file_name"`
	FileSizeBytes int64      `json:"file_size_bytes"`
	ContentHash   string     `json:"content_hash"`
	IdentityHash  string     `json:"identity_hash"`
	Shape         SaveShape  `json:"shape"`
	Format        SaveFormat `json:"format"`
	Emulator      string     `json:"emulator"`
	Core          string     `json:"core"`
	DownloadPath  string     `json:"download_path"`

	EmulatorVersion string         `json:"emulator_version"`
	CoreVersion     string         `json:"core_version"`
	Screenshot      *ScreenshotRef `json:"screenshot"`
}

type SnapshotState struct {
	ID              int            `json:"id"`
	FileName        string         `json:"file_name"`
	FileSizeBytes   int64          `json:"file_size_bytes"`
	ContentHash     string         `json:"content_hash"`
	EmulatorVersion string         `json:"emulator_version"`
	CoreVersion     string         `json:"core_version"`
	DownloadPath    string         `json:"download_path"`
	Screenshot      *ScreenshotRef `json:"screenshot"`
}

type Snapshot struct {
	ID               int             `json:"id"`
	Digest           string          `json:"digest"`
	Kind             SnapshotKind    `json:"kind"`
	ParentSnapshotID *int            `json:"parent_snapshot_id"`
	ChannelID        *string         `json:"channel_id"`
	Device           *SnapshotDevice `json:"device"`
	RomID            *int            `json:"rom_id"`
	IsHardcore       bool            `json:"is_hardcore"`
	CreatedAt        time.Time       `json:"created_at"`
	Save             *SnapshotSave   `json:"save"`

	States    map[string]map[string]SnapshotState `json:"states"`
	HeldBy    []HeldBy                            `json:"held_by"`
	Thumbnail *ScreenshotRef                      `json:"thumbnail"`
}

type Channel struct {
	ID                string    `json:"id"`
	Label             string    `json:"label"`
	IsPublic          bool      `json:"is_public"`
	IsHardcore        bool      `json:"is_hardcore"`
	IsOwn             bool      `json:"is_own"`
	CurrentSnapshotID *int      `json:"current_snapshot_id"`
	RomID             *int      `json:"rom_id"`
	RomFileID         *int      `json:"rom_file_id"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
	Current           *Snapshot `json:"current"`
	SnapshotCount     int       `json:"snapshot_count"`
}

type ManifestSave struct {
	Hash   string     `json:"hash"`
	Shape  SaveShape  `json:"shape"`
	Format SaveFormat `json:"format"`
	CopyOf int        `json:"-"`
}

func (s ManifestSave) MarshalJSON() ([]byte, error) {
	if s.CopyOf != 0 {
		return json.Marshal(struct {
			CopyOf int `json:"copy_of"`
		}{s.CopyOf})
	}
	return json.Marshal(struct {
		Hash   string     `json:"hash"`
		Shape  SaveShape  `json:"shape"`
		Format SaveFormat `json:"format"`
	}{s.Hash, s.Shape, s.Format})
}

func (s *ManifestSave) UnmarshalJSON(b []byte) error {
	var raw struct {
		Hash   string     `json:"hash"`
		Shape  SaveShape  `json:"shape"`
		Format SaveFormat `json:"format"`
		CopyOf int        `json:"copy_of"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*s = ManifestSave(raw)
	return nil
}

type Manifest struct {
	RomFileID                int           `json:"rom_file_id"`
	ChannelID                string        `json:"channel_id"`
	Label                    string        `json:"label,omitempty"`
	ExpectedCurrentID        *int          `json:"expected_current_id"`
	ParentSnapshotID         *int          `json:"parent_snapshot_id,omitempty"`
	Save                     *ManifestSave `json:"save,omitempty"`
	IsHardcore               bool          `json:"is_hardcore"`
	ApproveHardcoreDowngrade bool          `json:"approve_hardcore_downgrade,omitempty"`
	Emulator                 string        `json:"emulator,omitempty"`
	Core                     string        `json:"core,omitempty"`

	States          map[string]map[string]string `json:"states,omitempty"`
	EmulatorVersion string                       `json:"emulator_version,omitempty"`
	CoreVersion     string                       `json:"core_version,omitempty"`
}

type PushKind string

const (
	PushWritten           PushKind = "written"
	PushUnchanged         PushKind = "unchanged"
	PushMissing           PushKind = "missing"
	PushParentNotFound    PushKind = "parent_not_found"
	PushMoved             PushKind = "moved"
	PushHardcoreDowngrade PushKind = "hardcore_downgrade"
)

func PushKinds() []PushKind {
	return []PushKind{PushWritten, PushUnchanged, PushMissing, PushParentNotFound, PushMoved, PushHardcoreDowngrade}
}

type PushResult struct {
	Kind     PushKind
	Snapshot *Snapshot
	Current  *Snapshot
	Reason   ConflictReason
	Missing  []string
}

const parentNotFound = "Parent snapshot not found"

type pushBody struct {
	Missing           []string        `json:"missing"`
	Detail            json.RawMessage `json:"detail"`
	HardcoreDowngrade bool            `json:"hardcore_downgrade"`
	Current           *Snapshot       `json:"current"`
	Branch            *Snapshot       `json:"branch"`
	Reason            ConflictReason  `json:"reason"`
}

func ParsePushResponse(status int, body []byte) (PushResult, error) {
	unknown := &StatusError{Code: status, Body: string(bytes.TrimSpace(body))}
	switch status {
	case http.StatusCreated, http.StatusOK:
		var s Snapshot
		if err := json.Unmarshal(body, &s); err != nil {
			return PushResult{}, unknown
		}
		kind := PushWritten
		if status == http.StatusOK {
			kind = PushUnchanged
		}
		return PushResult{Kind: kind, Snapshot: &s}, nil
	}
	var b pushBody
	if err := json.Unmarshal(body, &b); err != nil {
		return PushResult{}, unknown
	}
	switch {
	case status == http.StatusBadRequest && len(b.Missing) > 0:
		return PushResult{Kind: PushMissing, Missing: b.Missing}, nil
	case status == http.StatusNotFound && detailIs(b.Detail, parentNotFound):
		return PushResult{Kind: PushParentNotFound}, nil
	case status == http.StatusConflict && b.HardcoreDowngrade:
		return PushResult{Kind: PushHardcoreDowngrade}, nil
	case status == http.StatusConflict && b.Branch != nil && slices.Contains(ConflictReasons(), b.Reason):
		return PushResult{Kind: PushMoved, Snapshot: b.Branch, Current: b.Current, Reason: b.Reason}, nil
	}
	return PushResult{}, unknown
}

func detailIs(raw json.RawMessage, want string) bool {
	var s string
	return json.Unmarshal(raw, &s) == nil && s == want
}
