package service

import (
	"errors"
	"sync"
	"time"
)

// Channel playback health statuses surfaced in the admin UI.
const (
	ChannelStatusOK       = "ok"        // upstream playlist reachable
	ChannelStatusAuth     = "auth"      // upstream returned 401/403
	ChannelStatusNotFound = "not_found" // upstream returned 404/410
	ChannelStatusError    = "error"     // any other failure
	ChannelStatusUnknown  = "unknown"   // never checked
)

// ChannelStatusInfo is the recorded playback status of one channel.
type ChannelStatusInfo struct {
	Status    string    `json:"status"`
	Message   string    `json:"message"`
	CheckedAt time.Time `json:"checked_at"`
}

const channelStatusMessageLimit = 200

var (
	channelStatusMu sync.RWMutex
	channelStatuses = make(map[string]ChannelStatusInfo) // key: normalized channel URL
)

// SetChannelStatus records the latest playback outcome for a channel.
func SetChannelStatus(cacheKey, status, message string) {
	if len(message) > channelStatusMessageLimit {
		message = message[:channelStatusMessageLimit]
	}
	channelStatusMu.Lock()
	defer channelStatusMu.Unlock()
	channelStatuses[cacheKey] = ChannelStatusInfo{
		Status:    status,
		Message:   message,
		CheckedAt: time.Now(),
	}
}

// EffectiveChannelStatus returns the recorded status for a channel, taking an
// active failure cooldown into account. Channels never checked report unknown.
func EffectiveChannelStatus(cacheKey string) ChannelStatusInfo {
	channelStatusMu.RLock()
	info, ok := channelStatuses[cacheKey]
	channelStatusMu.RUnlock()
	if !ok {
		return ChannelStatusInfo{Status: ChannelStatusUnknown}
	}
	if channelInCooldown(cacheKey) {
		out := info
		out.Status = ChannelStatusError
		if out.Message == "" {
			out.Message = "channel in failure cooldown"
		}
		return out
	}
	return info
}

// ClassifyUpstreamStatus maps an upstream HTTP status code to a channel status.
func ClassifyUpstreamStatus(code int) string {
	switch code {
	case 401, 403:
		return ChannelStatusAuth
	case 404, 410:
		return ChannelStatusNotFound
	default:
		return ChannelStatusError
	}
}

// recordChannelPlaylistStatus stores the outcome of a playlist fetch attempt.
func recordChannelPlaylistStatus(cacheKey string, err error) {
	if err == nil {
		SetChannelStatus(cacheKey, ChannelStatusOK, "")
		return
	}
	var uerr *UpstreamStatusError
	if errors.As(err, &uerr) {
		SetChannelStatus(cacheKey, ClassifyUpstreamStatus(uerr.Code), uerr.Status)
		return
	}
	SetChannelStatus(cacheKey, ChannelStatusError, err.Error())
}

// CheckChannelNow forces a fresh resolve+fetch for one channel and records the
// resulting status. Failure counters and caches are reset so a cooldown or
// backoff does not silence the check.
func CheckChannelNow(channelURL string, proxy bool) error {
	cacheKey := NormalizeYoutubeURL(channelURL)
	if cacheKey == "" {
		return errors.New("empty channel url")
	}
	clearChannelFailure(cacheKey)
	InvalidateYoutubeLiveM3U8(cacheKey)
	_, err := FetchChannelPlaylist(cacheKey, proxy)
	return err
}
