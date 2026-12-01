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
	channelMu       sync.Mutex
	channelFailures = make(map[string]int)
	failedChannels  = make(map[string]time.Time)
)

const (
	maxFailures     = 3
	failureCooldown = 12 * time.Hour
	// Refresh cached URLs this long before their expire timestamp.
	urlCacheRefreshAhead = 30 * time.Minute
)

func LoadChannelCache() {
	channels, err := GetAllChannel()
	if err != nil {
		log.Println(err)
		return
	}
	for _, v := range channels {
		channelURL := NormalizeYoutubeURL(v.URL)
		log.Println("caching", channelURL)
		_, err := GetYoutubeLiveM3U8(channelURL)
		if err != nil {
			log.Println(err)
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
		if failTime, failed := failedChannels[channelURL]; failed {
			if time.Since(failTime) < failureCooldown {
				log.Println("skipping failed channel (cooldown):", channelURL)
				continue
			}
			delete(failedChannels, channelURL)
			delete(channelFailures, channelURL)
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
			channelFailures[channelURL]++
			log.Println("channel failure count:", channelURL, channelFailures[channelURL])

			if channelFailures[channelURL] >= maxFailures {
				log.Println("channel failed too many times, putting in cooldown:", channelURL)
				failedChannels[channelURL] = time.Now()
			}
		} else {
			delete(channelFailures, channelURL)
			delete(failedChannels, channelURL)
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
	channelFailures = make(map[string]int)
	failedChannels = make(map[string]time.Time)
	resetYtdlFailureState()
}
