package firmware

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

type HardcoreDownload string

const (
	HardcoreClear HardcoreDownload = "clear"
	HardcoreKeep  HardcoreDownload = "keep"
)

func HardcoreDownloads() []HardcoreDownload {
	return []HardcoreDownload{HardcoreClear, HardcoreKeep}
}

const (
	autoSlot        = "auto"
	captureSlot     = "{slot}"
	timeOpen        = "{time:"
	stemPlaceholder = "{stem}"
	stateVar        = "state"
	coreFolderVar   = "core_folder"
)

var deviceVars = []string{"card", "roms", "bios", "saves"}

var rootStateVars = []string{"platform", coreFolderVar, "stem"}

func fixedSlot(s string) bool {
	return s == autoSlot || len(s) == 1 && s[0] >= '0' && s[0] <= '9'
}

type patternKind string

const (
	literalPart patternKind = "literal"
	stemPart    patternKind = "stem"
	slotPart    patternKind = "slot"
	timePart    patternKind = "time"
)

type patternPart struct {
	kind patternKind
	text string
}

type StatePattern struct {
	Pattern string
	Slot    string
	parts   []patternPart
}

func (p StatePattern) count(kind patternKind) int {
	n := 0
	for _, part := range p.parts {
		if part.kind == kind {
			n++
		}
	}
	return n
}

func parsePattern(pattern string) ([]patternPart, error) {
	if pattern == "" {
		return nil, errors.New("pattern is empty")
	}
	var parts []patternPart
	rest := pattern
	for rest != "" {
		i := strings.IndexAny(rest, "{}")
		if i < 0 {
			parts = append(parts, patternPart{kind: literalPart, text: rest})
			break
		}
		if i > 0 {
			parts = append(parts, patternPart{kind: literalPart, text: rest[:i]})
			rest = rest[i:]
		}
		end := strings.IndexByte(rest, '}')
		if rest[0] != '{' || end < 0 {
			return nil, fmt.Errorf("pattern %q has an unmatched brace", pattern)
		}
		switch token := rest[:end+1]; {
		case token == stemPlaceholder:
			parts = append(parts, patternPart{kind: stemPart})
		case token == captureSlot:
			parts = append(parts, patternPart{kind: slotPart})
		case strings.HasPrefix(token, timeOpen):
			parts = append(parts, patternPart{kind: timePart, text: token[len(timeOpen):end]})
		default:
			return nil, fmt.Errorf("pattern %q has unknown placeholder %s", pattern, token)
		}
		rest = rest[end+1:]
	}
	p := StatePattern{parts: parts}
	for _, kind := range []patternKind{slotPart, timePart} {
		if p.count(kind) > 1 {
			return nil, fmt.Errorf("pattern %q may hold only one {%s}", pattern, kind)
		}
	}
	return parts, nil
}

var layoutProbes = []time.Time{
	time.Date(2031, time.November, 28, 23, 47, 59, 0, time.UTC),
	time.Date(2031, time.January, 2, 3, 4, 5, 0, time.UTC),
}

func checkLayout(layout string) error {
	if strings.ContainsAny(layout, "{}/") {
		return fmt.Errorf("time layout %q must not contain {, } or /", layout)
	}
	for _, probe := range layoutProbes {
		t, err := time.Parse(layout, probe.Format(layout))
		if err != nil || !t.Equal(probe) {
			return fmt.Errorf("time layout %q does not round-trip to the second", layout)
		}
	}
	return nil
}

func (p StatePattern) name(stem, slot string, t time.Time) string {
	var b strings.Builder
	for _, part := range p.parts {
		switch part.kind {
		case literalPart:
			b.WriteString(part.text)
		case stemPart:
			b.WriteString(stem)
		case slotPart:
			b.WriteString(slot)
		case timePart:
			b.WriteString(t.Format(part.text))
		}
	}
	return b.String()
}

type patternMatch struct {
	slot string
	at   time.Time
}

func matchParts(parts []patternPart, name, stem string, m *patternMatch) bool {
	if len(parts) == 0 {
		return name == ""
	}
	p, rest := parts[0], parts[1:]
	switch p.kind {
	case literalPart:
		tail, ok := strings.CutPrefix(name, p.text)
		return ok && matchParts(rest, tail, stem, m)
	case slotPart:
		if name == "" || !fixedSlot(name[:1]) || !matchParts(rest, name[1:], stem, m) {
			return false
		}
		m.slot = name[:1]
		return true
	case stemPart:
		if stem != "" {
			tail, ok := strings.CutPrefix(name, stem)
			return ok && matchParts(rest, tail, stem, m)
		}
		for i := 1; i <= len(name); i++ {
			if matchParts(rest, name[i:], stem, m) {
				return true
			}
		}
	case timePart:
		for i := 1; i <= len(name); i++ {
			t, err := time.Parse(p.text, name[:i])
			if err != nil || t.Format(p.text) != name[:i] {
				continue
			}
			if matchParts(rest, name[i:], stem, m) {
				m.at = t
				return true
			}
		}
	}
	return false
}

type States struct {
	Root             Fact
	Slots            []StatePattern
	Screenshot       *Fact
	AutoPushes       bool
	HardcoreDownload HardcoreDownload
	Cores            map[string]string
	DefaultCore      map[string]string
}

func (s *States) UnmarshalTOML(data any) error {
	m, ok := data.(map[string]any)
	if !ok {
		return fmt.Errorf("states must be a table, got %T", data)
	}
	out := States{HardcoreDownload: HardcoreClear}
	for _, k := range sortedKeys(m) {
		v := m[k]
		var err error
		switch k {
		case "root":
			err = out.Root.UnmarshalTOML(v)
		case "screenshot":
			out.Screenshot = &Fact{}
			err = out.Screenshot.UnmarshalTOML(v)
		case "slots":
			out.Slots, err = statePatterns(v)
		case "auto_pushes":
			b, ok := v.(bool)
			if !ok {
				err = fmt.Errorf("must be a boolean, got %T", v)
			}
			out.AutoPushes = b
		case "hardcore_download":
			s, ok := v.(string)
			if !ok {
				err = fmt.Errorf("must be a string, got %T", v)
			}
			out.HardcoreDownload = HardcoreDownload(s)
		case "cores":
			out.Cores, err = stringTable(v)
		case "default_core":
			out.DefaultCore, err = stringTable(v)
		default:
			return fmt.Errorf("unknown key states.%s", k)
		}
		if err != nil {
			return fmt.Errorf("states.%s: %w", k, err)
		}
	}
	*s = out
	return nil
}

func stringTable(data any) (map[string]string, error) {
	m, ok := data.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("must be a table, got %T", data)
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("%s must be a string, got %T", k, v)
		}
		out[k] = s
	}
	return out, nil
}

func statePatterns(data any) ([]StatePattern, error) {
	var tables []map[string]any
	switch v := data.(type) {
	case []map[string]any:
		tables = v
	case []any:
		for _, e := range v {
			m, ok := e.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("entries must be inline tables, got %T", e)
			}
			tables = append(tables, m)
		}
	default:
		return nil, fmt.Errorf("must be an array of inline tables, got %T", data)
	}
	out := make([]StatePattern, 0, len(tables))
	for i, m := range tables {
		values, err := stringTable(m)
		if err != nil {
			return nil, fmt.Errorf("[%d]: %w", i, err)
		}
		for _, k := range sortedKeys(values) {
			if k != "pattern" && k != "slot" {
				return nil, fmt.Errorf("[%d]: unknown key %q", i, k)
			}
		}
		p := StatePattern{Pattern: values["pattern"], Slot: values["slot"]}
		if p.parts, err = parsePattern(p.Pattern); err != nil {
			return nil, fmt.Errorf("[%d]: %w", i, err)
		}
		out = append(out, p)
	}
	return out, nil
}

type StateRules struct {
	AutoPushes       bool
	HardcoreDownload HardcoreDownload

	root        string
	screenshot  string
	stem        string
	slots       []StatePattern
	cores       map[string]string
	defaultCore map[string]string
	vars        map[string]string
	getenv      func(string) string
}

func (f *Firmware) StateRules() (*StateRules, bool) {
	s := f.Def.States
	if s == nil {
		return nil, false
	}
	root, ok := s.Root.Pick(f.Version)
	if !ok || root.String() == "" {
		return nil, false
	}
	r := &StateRules{
		AutoPushes:       s.AutoPushes,
		HardcoreDownload: s.HardcoreDownload,
		root:             root.String(),
		slots:            s.Slots,
		cores:            s.Cores,
		defaultCore:      s.DefaultCore,
		vars:             map[string]string{"card": f.Card, "roms": f.Roms, "bios": f.Bios, "saves": f.Saves},
		getenv:           f.Host.Getenv,
	}
	if s.Screenshot != nil {
		if picked, ok := s.Screenshot.Pick(f.Version); ok {
			r.screenshot = picked.String()
		}
	}
	return r, true
}

func (r *StateRules) ForStem(stem string) *StateRules {
	out := *r
	out.stem = stem
	return &out
}

func (r *StateRules) Root(platform, coreFolder, stem string) (string, error) {
	vars := make(map[string]string, len(r.vars)+len(rootStateVars))
	for k, v := range r.vars {
		vars[k] = v
	}
	for i, v := range []string{platform, coreFolder, stem} {
		name := rootStateVars[i]
		if v == "" || v == "." || v == ".." || strings.Contains(v, "/") {
			return "", fmt.Errorf("states.root: %q is not a valid %s", v, name)
		}
		vars[name] = v
	}
	out, err := ExpandEnv(r.root, vars, r.getenv)
	if err != nil {
		return "", fmt.Errorf("states.root: %w", err)
	}
	return out, nil
}

func (r *StateRules) Match(name string) (slot string, t time.Time, ok bool) {
	for _, p := range r.slots {
		var m patternMatch
		if !matchParts(p.parts, name, r.stem, &m) {
			continue
		}
		if p.Slot != captureSlot {
			m.slot = p.Slot
		}
		return m.slot, m.at, true
	}
	return "", time.Time{}, false
}

func (r *StateRules) FileName(slot string, t time.Time) (string, bool) {
	if !fixedSlot(slot) {
		return "", false
	}
	for _, target := range []string{slot, captureSlot} {
		if target == captureSlot && slot == autoSlot {
			break
		}
		for _, p := range r.slots {
			if p.Slot != target || r.stem == "" && p.count(stemPart) > 0 {
				continue
			}
			name := p.name(r.stem, slot, t)
			if got, _, ok := r.Match(name); ok && got == slot {
				return name, true
			}
		}
	}
	return "", false
}

func (r *StateRules) Screenshot(stateName string) (string, bool) {
	base := strings.TrimSuffix(stateName, path.Ext(stateName))
	if r.screenshot == "" || base == "" {
		return "", false
	}
	name, err := Expand(r.screenshot, map[string]string{stateVar: base})
	if err != nil {
		return "", false
	}
	return name, true
}

func (r *StateRules) CoreID(coreFolder string) (string, bool) {
	id, ok := r.cores[coreFolder]
	return id, ok
}

func (r *StateRules) CoreFolder(coreID string) (string, bool) {
	if r.cores[coreID] == coreID && coreID != "" {
		return coreID, true
	}
	for _, folder := range sortedKeys(r.cores) {
		if r.cores[folder] == coreID {
			return folder, true
		}
	}
	return "", false
}

func (r *StateRules) DefaultCore(platform string) (string, bool) {
	id, ok := r.defaultCore[platform]
	return id, ok
}

func absoluteRoot(root string) bool {
	if strings.HasPrefix(root, "/") {
		return true
	}
	parts := scanTemplate(root)
	if len(parts) == 0 || !parts[0].isVar {
		return false
	}
	name := parts[0].name
	return slices.Contains(deviceVars, name) || IsEnvVar(name)
}

const sampleStem = "game"

func screenshotState(screenshot string, slots []StatePattern) (string, bool) {
	r := &StateRules{screenshot: screenshot, slots: slots}
	for _, p := range slots {
		for _, probe := range layoutProbes {
			for digit := range 10 {
				name, ok := r.Screenshot(p.name(sampleStem, strconv.Itoa(digit), probe))
				if !ok {
					continue
				}
				if _, _, matched := r.Match(name); matched {
					return name, true
				}
			}
		}
	}
	return "", false
}

func (v *validator) states() {
	s := v.d.States
	if s == nil {
		return
	}
	if !isSet(s.Root) {
		v.errorf("states.root: required")
	} else {
		vars := append(slices.Clone(deviceVars), rootStateVars...)
		v.fact("states.root", s.Root, factSpec{vars: vars})
		for i, l := range leaves(s.Root) {
			root := l.String()
			if root == "" {
				continue
			}
			p := leafPath("states.root", s.Root, i)
			if !slices.Contains(Variables(root), coreFolderVar) {
				v.errorf("%s: must contain {%s}", p, coreFolderVar)
			}
			if !absoluteRoot(root) {
				v.errorf("%s: root must be an absolute path", p)
			}
		}
	}
	if s.Screenshot != nil {
		v.fact("states.screenshot", *s.Screenshot, factSpec{vars: []string{stateVar}})
		for i, l := range leaves(*s.Screenshot) {
			p := leafPath("states.screenshot", *s.Screenshot, i)
			vars := Variables(l.String())
			for _, name := range vars {
				if IsEnvVar(name) {
					v.errorf("%s: template variable {%s} is not available here", p, name)
				}
			}
			if l.String() != "" && !slices.Contains(vars, stateVar) {
				v.errorf("%s: must contain {%s}", p, stateVar)
			}
			if strings.Contains(l.String(), "/") {
				v.errorf("%s: must not contain /", p)
			}
			if name, ok := screenshotState(l.String(), s.Slots); ok {
				v.errorf("%s: thumbnail %q matches a slot pattern", p, name)
			}
		}
	}
	v.stateSlots(s.Slots)
	if !slices.Contains(HardcoreDownloads(), s.HardcoreDownload) {
		v.errorf("states.hardcore_download: %q is not one of %s", s.HardcoreDownload, joinEnum(HardcoreDownloads()))
	}
	for _, folder := range sortedKeys(s.Cores) {
		v.coreName("states.cores."+folder, s.Cores[folder])
	}
	for _, slug := range sortedKeys(s.DefaultCore) {
		p := "states.default_core." + slug
		if !v.known[slug] {
			v.errorf("%s: unknown platform slug", p)
		}
		v.coreName(p, s.DefaultCore[slug])
	}
}

func (v *validator) coreName(p, id string) {
	if id == "" || strings.Contains(id, ":") {
		v.errorf("%s: core %q must be non-empty and hold no \":\"", p, id)
	}
}

func (v *validator) stateSlots(slots []StatePattern) {
	if len(slots) == 0 {
		v.errorf("states.slots: required")
	}
	fixed := map[string]bool{}
	for i, p := range slots {
		at := fmt.Sprintf("states.slots[%d]", i)
		captures := p.count(slotPart) > 0
		switch {
		case p.Slot == captureSlot:
			if !captures {
				v.errorf("%s.slot: {slot} needs {slot} in the pattern", at)
			}
		case !fixedSlot(p.Slot):
			v.errorf("%s.slot: %q is not one of auto, 0 to 9, {slot}", at, p.Slot)
		case captures:
			v.errorf("%s.slot: a pattern with {slot} must map to {slot}", at)
		case fixed[p.Slot]:
			v.errorf("%s.slot: %q already has a pattern", at, p.Slot)
		default:
			fixed[p.Slot] = true
		}
		if strings.Contains(p.Pattern, "/") {
			v.errorf("%s.pattern: must be a file name, without /", at)
		}
		for _, part := range p.parts {
			if part.kind != timePart {
				continue
			}
			if err := checkLayout(part.text); err != nil {
				v.errorf("%s.pattern: %v", at, err)
			}
		}
	}
}
