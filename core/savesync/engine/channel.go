package engine

import (
	"crypto/rand"
	"fmt"
	"strings"

	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
)

const defaultChannelLabel = "default"

type Pick struct {
	Channel *romm.Channel
	Create  bool
	Reason  savesync.Reason
	Seeded  string
}

func PickChannel(channels []romm.Channel, recorded, chosen, legacyLabel string) Pick {
	if chosen != "" {
		if c := channelByID(channels, chosen); c != nil {
			return Pick{Channel: c}
		}
		return Pick{Reason: savesync.ReasonNeedsChannelChoice}
	}
	if recorded != "" {
		if c := channelByID(channels, recorded); c != nil {
			return Pick{Channel: c}
		}
	}
	if legacyLabel != "" {
		if c := newestOwnLabelled(channels, legacyLabel); c != nil {
			return Pick{Channel: c, Seeded: c.ID}
		}
	}
	if c := newestOwnLabelled(channels, defaultChannelLabel); c != nil {
		return Pick{Channel: c}
	}
	return Pick{Create: true}
}

func channelByID(channels []romm.Channel, id string) *romm.Channel {
	for i := range channels {
		if channels[i].ID == id {
			return &channels[i]
		}
	}
	return nil
}

func newestOwnLabelled(channels []romm.Channel, label string) *romm.Channel {
	var best *romm.Channel
	for i := range channels {
		c := &channels[i]
		if !c.IsOwn || !strings.EqualFold(c.Label, label) {
			continue
		}
		if best == nil || channelNewer(c, best) {
			best = c
		}
	}
	return best
}

func channelNewer(a, b *romm.Channel) bool {
	switch {
	case a.Current != nil && b.Current == nil:
		return true
	case a.Current == nil && b.Current != nil:
		return false
	case a.Current != nil && !a.Current.CreatedAt.Equal(b.Current.CreatedAt):
		return a.Current.CreatedAt.After(b.Current.CreatedAt)
	}
	return a.UpdatedAt.After(b.UpdatedAt)
}

func NewChannelID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate channel id: %w", err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
