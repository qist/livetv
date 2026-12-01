package service

import (
	"log"
	"regexp"
	"sync"
	"time"

	"github.com/qist/livetv/global"
	"github.com/qist/livetv/util"
)

var expireRegex = regexp.MustCompile(`/expire/(\d+)/`)

// Channel failure tracking
var (
	channelStateMu  sync.Mutex
	channelFailures = make(map[string]int)
	failedChannels  = make(map[string]time.Time)
)

const (
	maxFailures     = 3
	failureCooldown = 12 * time.Hour
	// Refresh cached URLs this long before their expire timestamp.
	urlCacheRefreshAhead = 30 * time.Minute
)

// channelInCooldown reports whether a channel recently failed too many times
// and should not be re-resolved yet. Expired cooldowns are cleaned up here.
func channelInCooldown(cacheKey string) bool {
	channelStateMu.Lock()
	defer channelStateMu.Unlock()
	failTime, failed := failedChannels[cacheKey]
	if !failed {
		return false
	}
	if time.Since(failTime) >= failureCooldown {
		delete(failedChannels, cacheKey)
		delete(channelFailures, cacheKey)
		return false
	}
	return true
}

func recordChannelFailure(cacheKey string) int {
	channelStateMu.Lock()
	defer channelStateMu.Unlock()
	channelFailures[cacheKey]++
	if channelFailures[cacheKey] >= maxFailures {
		log.Println("channel failed too many times, putting in cooldown:", cacheKey)
		failedChannels[cacheKey] = time.Now()
	}
	return channelFailures[cacheKey]
}

func clearChannelFailure(cacheKey string) {
	channelStateMu.Lock()
	defer channelStateMu.Unlock()
	delete(channelFailures, cacheKey)
	delete(failedChannels, cacheKey)
}

func LoadChannelCache() {
	channels, err := GetAllChannel()
	if err != nil {
		log.Println(err)
		return
	}
	for _, v := range channels {
		channelURL := NormalizeYoutubeURL(v.URL)
		log.Println("caching", channelURL)
		// Full check (resolve + fetch playlist) so channel statuses are
		// populated right after startup instead of waiting for the cron job.
		if err := CheckChannelNow(v.URL, v.Proxy); err != nil {
			log.Println("[status check]", channelURL, err)
			continue
		}
		log.Println(channelURL, "cached")
	}
}

func liveURLExpired(liveURL string) bool {
	matched := expireRegex.FindStringSubmatch(liveURL)
	if len(matched) < 2 {
		return false
	}
	return time.Now().After(time.Unix(util.String2Int64(matched[1]), 0))
}

// liveURLNeedsRefresh reports whether a cached live URL should be re-resolved
// by the periodic refresh job: it has no expire timestamp (so its validity is
// unknown) or it expires within the refresh-ahead window.
func liveURLNeedsRefresh(liveURL string, ahead time.Duration) bool {
	matched := expireRegex.FindStringSubmatch(liveURL)
	if len(matched) < 2 {
		return true
	}
	return time.Now().After(time.Unix(util.String2Int64(matched[1]), 0).Add(-ahead))
}

// InvalidateYoutubeLiveM3U8 drops the cached live URL and playlist for a
// channel so the next request resolves a fresh URL via yt-dlp.
func InvalidateYoutubeLiveM3U8(cacheKey string) {
	global.URLCache.Delete(cacheKey)
	global.M3U8Cache.Delete(cacheKey)
	clearYtdlFailure(cacheKey)
}

func UpdateURLCache() {
	channels, err := GetAllChannel()
	if err != nil {
		log.Println(err)
		return
	}
	for _, v := range channels {
		channelURL := NormalizeYoutubeURL(v.URL)
		if channelInCooldown(channelURL) {
			log.Println("skipping failed channel (cooldown):", channelURL)
			continue
		}

		// Drop URLs that are expired or about to expire so the refresh below
		// actually re-resolves them instead of silently reusing the cache.
		if cached, ok := global.URLCache.Load(channelURL); ok {
			if liveURLNeedsRefresh(cached.(string), urlCacheRefreshAhead) {
				log.Println("cached url expired or expiring soon, refreshing", channelURL)
				global.URLCache.Delete(channelURL)
			}
		}

		log.Println("caching", channelURL)
		_, err := GetYoutubeLiveM3U8(channelURL)
		if err != nil {
			log.Println(err)
			count := recordChannelFailure(channelURL)
			recordChannelPlaylistStatus(channelURL, err)
			log.Println("channel failure count:", channelURL, count)
		} else {
			clearChannelFailure(channelURL)
			SetChannelStatus(channelURL, ChannelStatusOK, "")
			log.Println(channelURL, "cached")
		}
	}
	global.URLCache.Range(func(k, v any) bool {
		value := v.(string)
		matched := expireRegex.FindStringSubmatch(value)
		if len(matched) < 2 {
			// No expire timestamp found; the cached value is stale/invalid.
			global.URLCache.Delete(k)
			return true
		}
		expireTime := time.Unix(util.String2Int64(matched[1]), 0)
		if time.Now().After(expireTime) {
			global.URLCache.Delete(k)
		}
		return true
	})
}

func ResetYtdlCaches() {
	global.URLCache.Range(func(k, v any) bool {
		global.URLCache.Delete(k)
		return true
	})
	channelStateMu.Lock()
	channelFailures = make(map[string]int)
	failedChannels = make(map[string]time.Time)
	channelStateMu.Unlock()
	resetYtdlFailureState()
}
