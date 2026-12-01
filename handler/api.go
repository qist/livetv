package handler

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"github.com/qist/livetv/global"
	"github.com/qist/livetv/model"
	"github.com/qist/livetv/service"
	"github.com/qist/livetv/util"

	"golang.org/x/text/language"
)

var langMatcher = language.NewMatcher([]language.Tag{
	language.English,
	language.Chinese,
})

func IndexHandler(c *gin.Context) {
	if sessions.Default(c).Get("logined") != true {
		c.Redirect(http.StatusFound, "/login")
	}
	acceptLang := c.Request.Header.Get("Accept-Language")
	langTag, _ := language.MatchStrings(langMatcher, acceptLang)

	baseUrl, err := service.GetConfig("base_url")
	if err != nil {
		log.Println(err.Error())
		c.HTML(http.StatusInternalServerError, "error.html", gin.H{
			"ErrMsg": err.Error(),
		})
		return
	}
	m3uFilename, err := service.GetConfig("m3u_filename")
	if err != nil {
		m3uFilename = "lives"
	}
	m3uFilenameValue := m3uFilename
	m3uFilename = service.DeriveM3UFilename(m3uFilenameValue)
	txtFilename := service.DeriveTxtFilename(m3uFilenameValue)
	channelParam, err := service.GetConfig("channel_param")
	if err != nil {
		channelParam = "c"
	}
	channelModels, err := service.GetAllChannel()
	if err != nil {
		log.Println(err.Error())
		c.HTML(http.StatusInternalServerError, "error.html", gin.H{
			"ErrMsg": err.Error(),
		})
		return
	}
	var m3uName string
	// Check if the matched language is any variant of Chinese
	isChinese := false
	langStr := langTag.String()
	if strings.HasPrefix(langStr, "zh") || langStr == "zh" {
		isChinese = true
	}
	if isChinese {
		m3uName = "M3U 频道列表"
	} else {
		m3uName = "M3U File"
	}
	var txtName string
	if isChinese {
		txtName = "TXT 频道列表"
	} else {
		txtName = "TXT File"
	}
	channels := make([]Channel, len(channelModels)+2)
	channels[0] = Channel{
		ID:   0,
		Name: m3uName,
		M3U8: service.BuildPlaylistFileURL(baseUrl, m3uFilename),
	}
	channels[1] = Channel{
		ID:   0,
		Name: txtName,
		M3U8: service.BuildPlaylistFileURL(baseUrl, txtFilename),
	}
	for i, v := range channelModels {
		channelID := strconv.Itoa(int(v.ID))
		if v.CustomID != "" {
			channelID = v.CustomID
		}
		channels[i+2] = Channel{
			ID:        v.ID,
			CustomID:  v.CustomID,
			Name:      v.Name,
			URL:       v.URL,
			M3U8:      service.BuildLiveM3U8URL(baseUrl, channelParam, channelID),
			Proxy:     v.Proxy,
			GroupName: v.GroupName,
		}
	}
	groupNames, err := service.GetAllGroupNames()
	if err != nil {
		groupNames = []string{service.DefaultGroupName}
	}
	conf, err := loadConfig()
	if err != nil {
		log.Println(err.Error())
		c.HTML(http.StatusInternalServerError, "error.html", gin.H{
			"ErrMsg": err.Error(),
		})
		return
	}

	var templateFilename string
	if isChinese {
		templateFilename = "index-zh.html"
	} else {
		templateFilename = "index.html"
	}
	c.HTML(http.StatusOK, templateFilename, gin.H{
		"Channels":   channels,
		"Configs":    conf,
		"GroupNames": groupNames,
	})
}

// cookieFileCache caches the cookies file content to avoid reading disk on every request.
var cookieFileCache atomic.Value // string

func loadConfig() (Config, error) {
	var conf Config
	if cmd, err := service.GetConfig("ytdl_cmd"); err != nil {
		return conf, err
	} else {
		conf.Cmd = cmd
	}
	if args, err := service.GetConfig("ytdl_args"); err != nil {
		return conf, err
	} else {
		conf.Args = args
	}
	if cookies, err := service.GetConfig("ytdl_cookies"); err != nil {
		conf.Cookies = ""
	} else {
		conf.Cookies = cookies
	}
	if cookiesDomain, err := service.GetConfig("ytdl_cookies_domain"); err != nil {
		conf.CookiesDomain = ""
	} else {
		conf.CookiesDomain = cookiesDomain
	}
	if conf.Cookies != "" {
		cookiePath := conf.Cookies
		if !filepath.IsAbs(cookiePath) {
			datadir := os.Getenv("LIVETV_DATADIR")
			if datadir == "" {
				datadir = "./data"
			}
			cookiePath = filepath.Join(datadir, cookiePath)
		}
		// Try the cached content first; fall back to disk read on miss.
		if cached, ok := cookieFileCache.Load().(string); ok && cached != "" {
			conf.CookiesContent = cached
		} else if b, err := os.ReadFile(cookiePath); err == nil {
			content := string(b)
			cookieFileCache.Store(content)
			conf.CookiesContent = content
		}
	}
	if ytdlTimeout, err := service.GetConfig("ytdl_timeout"); err != nil {
		conf.YtdlTimeout = "20"
	} else {
		conf.YtdlTimeout = ytdlTimeout
	}
	if burl, err := service.GetConfig("base_url"); err != nil {
		return conf, err
	} else {
		conf.BaseURL = burl
	}
	if m3uFilename, err := service.GetConfig("m3u_filename"); err != nil {
		conf.M3UFilename = "lives"
	} else {
		conf.M3UFilename = service.NormalizePlaylistBaseName(m3uFilename)
	}
	if channelParam, err := service.GetConfig("channel_param"); err != nil {
		conf.ChannelParam = "c"
	} else {
		conf.ChannelParam = channelParam
	}
	if tsTimeout, err := service.GetConfig("ts_timeout"); err != nil {
		conf.TSTimeout = "30"
	} else {
		conf.TSTimeout = tsTimeout
	}
	if tsCacheMaxSize, err := service.GetConfig("ts_cache_max_size"); err != nil {
		conf.TSCacheMaxSize = "200"
	} else {
		conf.TSCacheMaxSize = tsCacheMaxSize
	}
	if youtubeM3UGroups, err := service.GetConfig("youtube_m3u_groups"); err != nil {
		conf.YoutubeM3UGroups = "YouTube"
	} else {
		conf.YoutubeM3UGroups = youtubeM3UGroups
	}
	if tokenEnabled, err := service.GetConfig("token_enabled"); err == nil {
		v := strings.TrimSpace(strings.ToLower(tokenEnabled))
		conf.TokenEnabled = v == "1" || v == "true" || v == "yes" || v == "on"
	}
	if tokenParam, err := service.GetConfig("token_param"); err != nil {
		conf.TokenParam = "token"
	} else {
		conf.TokenParam = tokenParam
	}
	conf.TokenParam = strings.TrimSpace(conf.TokenParam)
	if conf.TokenParam == "" {
		conf.TokenParam = "token"
	}
	if tokenValue, err := service.GetConfig("token_value"); err != nil {
		conf.TokenValue = "livetv"
	} else {
		conf.TokenValue = tokenValue
	}
	conf.TokenValue = strings.TrimSpace(conf.TokenValue)
	if conf.TokenValue == "" {
		conf.TokenValue = "livetv"
	}
	return conf, nil
}

func NewChannelHandler(c *gin.Context) {
	if sessions.Default(c).Get("logined") != true {
		c.Redirect(http.StatusFound, "/login")
	}
	chName := c.PostForm("name")
	chURL := c.PostForm("url")
	chCustomID := strings.TrimSpace(c.PostForm("custom_id"))
	chGroupName := strings.TrimSpace(c.PostForm("group_name"))
	if chName == "" || chURL == "" {
		c.Redirect(http.StatusFound, "/")
		return
	}
	chProxy := c.PostForm("proxy") != ""
	mch := model.Channel{
		CustomID:  chCustomID,
		Name:      chName,
		URL:       chURL,
		Proxy:     chProxy,
		GroupName: chGroupName,
	}
	err := service.SaveChannel(mch)
	if err != nil {
		log.Println(err.Error())
		c.HTML(http.StatusInternalServerError, "error.html", gin.H{
			"ErrMsg": err.Error(),
		})
		return
	}
	c.Redirect(http.StatusFound, "/")
}

func DeleteChannelHandler(c *gin.Context) {
	if sessions.Default(c).Get("logined") != true {
		c.Redirect(http.StatusFound, "/login")
	}
	chID := util.String2Uint(c.Query("id"))
	if chID == 0 {
		c.HTML(http.StatusInternalServerError, "error.html", gin.H{
			"ErrMsg": "empty id",
		})
		return
	}
	err := service.DeleteChannel(chID)
	if err != nil {
		log.Println(err.Error())
		c.HTML(http.StatusInternalServerError, "error.html", gin.H{
			"ErrMsg": err.Error(),
		})
		return
	}
	c.Redirect(http.StatusFound, "/")
}

func UpdateChannelHandler(c *gin.Context) {
	if sessions.Default(c).Get("logined") != true {
		c.Redirect(http.StatusFound, "/login")
	}
	chID := util.String2Uint(c.PostForm("id"))
	if chID == 0 {
		c.HTML(http.StatusInternalServerError, "error.html", gin.H{
			"ErrMsg": "empty id",
		})
		return
	}
	existing, err := service.GetChannel(chID)
	if err != nil {
		log.Println(err.Error())
		c.HTML(http.StatusInternalServerError, "error.html", gin.H{
			"ErrMsg": err.Error(),
		})
		return
	}
	chName := c.PostForm("name")
	chURL := c.PostForm("url")
	chCustomID := strings.TrimSpace(c.PostForm("custom_id"))
	chGroupName := strings.TrimSpace(c.PostForm("group_name"))
	if chName == "" || chURL == "" {
		c.Redirect(http.StatusFound, "/")
		return
	}
	if chCustomID == "" {
		if strings.TrimSpace(existing.CustomID) != "" {
			chCustomID = existing.CustomID
		} else {
			chCustomID = strconv.Itoa(int(chID))
		}
	}
	chProxy := c.PostForm("proxy") != ""
	mch := model.Channel{
		ID:        existing.ID,
		CustomID:  chCustomID,
		Name:      chName,
		URL:       chURL,
		Proxy:     chProxy,
		GroupName: chGroupName,
	}
	err = service.SaveChannel(mch)
	if err != nil {
		log.Println(err.Error())
		c.HTML(http.StatusInternalServerError, "error.html", gin.H{
			"ErrMsg": err.Error(),
		})
		return
	}
	c.Redirect(http.StatusFound, "/")
}

func UpdateConfigHandler(c *gin.Context) {
	if sessions.Default(c).Get("logined") != true {
		c.Redirect(http.StatusFound, "/login")
	}
	ytdlChanged := false
	ytdlCmd := c.PostForm("cmd")
	ytdlArgs := c.PostForm("args")
	ytdlCookiesContent, hasYtdlCookiesContent := c.GetPostForm("cookies_content")
	ytdlCookiesDomain, hasYtdlCookiesDomain := c.GetPostForm("cookies_domain")
	ytdlTimeout := c.PostForm("ytdl_timeout")
	baseUrl := strings.TrimSuffix(c.PostForm("baseurl"), "/")
	m3uFilename := c.PostForm("m3u_filename")
	channelParam := c.PostForm("channel_param")
	tsTimeout := c.PostForm("ts_timeout")
	tsCacheMaxSize := c.PostForm("ts_cache_max_size")
	youtubeM3UGroups, hasYoutubeM3UGroups := c.GetPostForm("youtube_m3u_groups")
	tokenEnabled := c.PostForm("token_enabled") != ""
	tokenParam, hasTokenParam := c.GetPostForm("token_param")
	tokenValue, hasTokenValue := c.GetPostForm("token_value")
	if len(ytdlCmd) > 0 {
		err := service.SetConfig("ytdl_cmd", ytdlCmd)
		if err != nil {
			log.Println(err.Error())
			c.HTML(http.StatusInternalServerError, "error.html", gin.H{
				"ErrMsg": err.Error(),
			})
			return
		}
		ytdlChanged = true
	}
	if len(ytdlArgs) > 0 {
		err := service.SetConfig("ytdl_args", ytdlArgs)
		if err != nil {
			log.Println(err.Error())
			c.HTML(http.StatusInternalServerError, "error.html", gin.H{
				"ErrMsg": err.Error(),
			})
			return
		}
		ytdlChanged = true
	}
	if hasYtdlCookiesDomain {
		err := service.SetConfig("ytdl_cookies_domain", strings.TrimSpace(ytdlCookiesDomain))
		if err != nil {
			log.Println(err.Error())
			c.HTML(http.StatusInternalServerError, "error.html", gin.H{
				"ErrMsg": err.Error(),
			})
			return
		}
	}
	if hasYtdlCookiesContent {
		datadir := os.Getenv("LIVETV_DATADIR")
		if datadir == "" {
			datadir = "./data"
		}
		cookieFilename := "cookies.txt"
		cookiePath := filepath.Join(datadir, cookieFilename)
		cleanContent := strings.TrimSpace(ytdlCookiesContent)
		if cleanContent == "" {
			_ = os.Remove(cookiePath)
			cookieFileCache.Store("") // invalidate cached cookies content
			if err := service.SetConfig("ytdl_cookies", ""); err != nil {
				log.Println(err.Error())
				c.HTML(http.StatusInternalServerError, "error.html", gin.H{
					"ErrMsg": err.Error(),
				})
				return
			}
			ytdlChanged = true
		} else {
			finalContent := cleanContent
			if !looksLikeNetscapeCookies(finalContent) {
				domain := strings.TrimSpace(ytdlCookiesDomain)
				if domain == "" {
					c.HTML(http.StatusBadRequest, "error.html", gin.H{
						"ErrMsg": "Cookies domain is required when pasting Cookie header format.",
					})
					return
				}
				converted, convErr := convertCookieHeaderToNetscape(finalContent, domain)
				if convErr != nil {
					c.HTML(http.StatusBadRequest, "error.html", gin.H{
						"ErrMsg": convErr.Error(),
					})
					return
				}
				finalContent = converted
			}
			if err := os.MkdirAll(datadir, 0755); err != nil {
				log.Println(err.Error())
				c.HTML(http.StatusInternalServerError, "error.html", gin.H{
					"ErrMsg": err.Error(),
				})
				return
			}
			if err := os.WriteFile(cookiePath, []byte(finalContent), 0600); err != nil {
				log.Println(err.Error())
				c.HTML(http.StatusInternalServerError, "error.html", gin.H{
					"ErrMsg": err.Error(),
				})
				return
			}
			cookieFileCache.Store(finalContent) // update cache with new content
			if err := service.SetConfig("ytdl_cookies", cookieFilename); err != nil {
				log.Println(err.Error())
				c.HTML(http.StatusInternalServerError, "error.html", gin.H{
					"ErrMsg": err.Error(),
				})
				return
			}
			ytdlChanged = true
		}
	}
	if len(ytdlTimeout) > 0 {
		err := service.SetConfig("ytdl_timeout", ytdlTimeout)
		if err != nil {
			log.Println(err.Error())
			c.HTML(http.StatusInternalServerError, "error.html", gin.H{
				"ErrMsg": err.Error(),
			})
			return
		}
		ytdlChanged = true
	}
	if len(baseUrl) > 0 {
		err := service.SetConfig("base_url", baseUrl)
		if err != nil {
			log.Println(err.Error())
			c.HTML(http.StatusInternalServerError, "error.html", gin.H{
				"ErrMsg": err.Error(),
			})
			return
		}
	}
	if len(m3uFilename) > 0 {
		err := service.SetConfig("m3u_filename", m3uFilename)
		if err != nil {
			log.Println(err.Error())
			c.HTML(http.StatusInternalServerError, "error.html", gin.H{
				"ErrMsg": err.Error(),
			})
			return
		}
	}
	if len(channelParam) > 0 {
		err := service.SetConfig("channel_param", channelParam)
		if err != nil {
			log.Println(err.Error())
			c.HTML(http.StatusInternalServerError, "error.html", gin.H{
				"ErrMsg": err.Error(),
			})
			return
		}
	}
	if len(tsTimeout) > 0 {
		err := service.SetConfig("ts_timeout", tsTimeout)
		if err != nil {
			log.Println(err.Error())
			c.HTML(http.StatusInternalServerError, "error.html", gin.H{
				"ErrMsg": err.Error(),
			})
			return
		}
	}
	if len(tsCacheMaxSize) > 0 {
		err := service.SetConfig("ts_cache_max_size", tsCacheMaxSize)
		if err != nil {
			log.Println(err.Error())
			c.HTML(http.StatusInternalServerError, "error.html", gin.H{
				"ErrMsg": err.Error(),
			})
			return
		}
	}
	if hasYoutubeM3UGroups {
		youtubeM3UGroups = strings.TrimSpace(youtubeM3UGroups)
		if youtubeM3UGroups == "" {
			youtubeM3UGroups = "YouTube"
		}
		if err := service.SetConfig("youtube_m3u_groups", youtubeM3UGroups); err != nil {
			log.Println(err.Error())
			c.HTML(http.StatusInternalServerError, "error.html", gin.H{
				"ErrMsg": err.Error(),
			})
			return
		}
	}
	if tokenEnabled {
		if err := service.SetConfig("token_enabled", "1"); err != nil {
			log.Println(err.Error())
			c.HTML(http.StatusInternalServerError, "error.html", gin.H{
				"ErrMsg": err.Error(),
			})
			return
		}
	} else {
		if err := service.SetConfig("token_enabled", "0"); err != nil {
			log.Println(err.Error())
			c.HTML(http.StatusInternalServerError, "error.html", gin.H{
				"ErrMsg": err.Error(),
			})
			return
		}
	}
	if hasTokenParam {
		tokenParam = strings.TrimSpace(tokenParam)
		if tokenParam == "" {
			tokenParam = "token"
		}
		if err := service.SetConfig("token_param", tokenParam); err != nil {
			log.Println(err.Error())
			c.HTML(http.StatusInternalServerError, "error.html", gin.H{
				"ErrMsg": err.Error(),
			})
			return
		}
	}
	if hasTokenValue {
		tokenValue = strings.TrimSpace(tokenValue)
		if tokenValue == "" {
			tokenValue = "livetv"
		}
		if err := service.SetConfig("token_value", tokenValue); err != nil {
			log.Println(err.Error())
			c.HTML(http.StatusInternalServerError, "error.html", gin.H{
				"ErrMsg": err.Error(),
			})
			return
		}
	}
	if ytdlChanged {
		service.ResetYtdlCaches()
	}
	c.Redirect(http.StatusFound, "/")
}

type channelStatusEntry struct {
	ID        uint   `json:"id"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	Status    string `json:"status"`
	Message   string `json:"message"`
	CheckedAt string `json:"checked_at"`
}

func ChannelStatusHandler(c *gin.Context) {
	if sessions.Default(c).Get("logined") != true {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	channelModels, err := service.GetAllChannel()
	if err != nil {
		log.Println(err.Error())
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	entries := make([]channelStatusEntry, 0, len(channelModels))
	for _, v := range channelModels {
		info := service.EffectiveChannelStatus(service.NormalizeYoutubeURL(v.URL))
		entries = append(entries, channelStatusEntry{
			ID:        v.ID,
			Name:      v.Name,
			URL:       v.URL,
			Status:    info.Status,
			Message:   info.Message,
			CheckedAt: info.CheckedAt.Format("2006-01-02 15:04:05"),
		})
	}
	c.JSON(http.StatusOK, gin.H{"channels": entries})
}

func ChannelStatusCheckHandler(c *gin.Context) {
	if sessions.Default(c).Get("logined") != true {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	idStr := strings.TrimSpace(c.Query("id"))
	if idStr == "" {
		// Check all channels in the background; poll /api/channel_status for results.
		go func() {
			channelModels, err := service.GetAllChannel()
			if err != nil {
				log.Println(err.Error())
				return
			}
			for _, v := range channelModels {
				if err := service.CheckChannelNow(v.URL, v.Proxy); err != nil {
					log.Println("[status check]", service.NormalizeYoutubeURL(v.URL), err)
				}
			}
			log.Println("[status check] all channels checked")
		}()
		c.JSON(http.StatusOK, gin.H{"started": true})
		return
	}
	chID := util.String2Uint(idStr)
	if chID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "empty id"})
		return
	}
	ch, err := service.GetChannel(chID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	// The outcome (including the error) is recorded via the channel status registry.
	_ = service.CheckChannelNow(ch.URL, ch.Proxy)
	info := service.EffectiveChannelStatus(service.NormalizeYoutubeURL(ch.URL))
	c.JSON(http.StatusOK, gin.H{
		"id":         ch.ID,
		"status":     info.Status,
		"message":    info.Message,
		"checked_at": info.CheckedAt.Format("2006-01-02 15:04:05"),
	})
}

func looksLikeNetscapeCookies(content string) bool {
	if strings.HasPrefix(strings.TrimSpace(content), "# Netscape HTTP Cookie File") {
		return true
	}
	return strings.Contains(content, "\t")
}

func convertCookieHeaderToNetscape(header string, domain string) (string, error) {
	if !strings.Contains(header, "=") {
		return "", fmt.Errorf("Invalid cookies content.")
	}
	domain = strings.TrimSpace(domain)
	if domain == "" {
		return "", fmt.Errorf("Cookies domain is required.")
	}
	includeSubdomain := "FALSE"
	if strings.HasPrefix(domain, ".") {
		includeSubdomain = "TRUE"
	}
	cleanHeader := strings.TrimSpace(header)
	parts := strings.Split(cleanHeader, ";")
	var b strings.Builder
	b.WriteString("# Netscape HTTP Cookie File\n")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			continue
		}
		name := strings.TrimSpace(kv[0])
		value := strings.TrimSpace(kv[1])
		if name == "" {
			continue
		}
		secure := "FALSE"
		if strings.HasPrefix(name, "__Secure-") || strings.HasPrefix(name, "__Host-") {
			secure = "TRUE"
		}
		b.WriteString(domain)
		b.WriteString("\t")
		b.WriteString(includeSubdomain)
		b.WriteString("\t")
		b.WriteString("/")
		b.WriteString("\t")
		b.WriteString(secure)
		b.WriteString("\t")
		b.WriteString("0")
		b.WriteString("\t")
		b.WriteString(name)
		b.WriteString("\t")
		b.WriteString(value)
		b.WriteString("\n")
	}
	return b.String(), nil
}

func LogHandler(c *gin.Context) {
	if sessions.Default(c).Get("logined") != true {
		c.Redirect(http.StatusFound, "/login")
		return
	}
	tail := strings.ToLower(strings.TrimSpace(c.Query("tail")))
	if tail == "1" || tail == "true" || tail == "yes" {
		streamLog(c)
		return
	}

	if global.LogFilePath != "" {
		if _, err := os.Stat(global.LogFilePath); err == nil {
			c.File(global.LogFilePath)
			return
		}
	}
	// Fallback to in-memory buffer when no log file exists.
	c.Header("Content-Type", "text/plain; charset=utf-8")
	for _, line := range global.LogStreamBuffer.Snapshot() {
		_, _ = c.Writer.Write([]byte(line + "\n"))
	}
}

func streamLog(c *gin.Context) {
	c.Header("Content-Type", "text/plain; charset=utf-8")
	c.Header("Cache-Control", "no-store")
	c.Header("X-Accel-Buffering", "no")
	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		return
	}
	for _, line := range global.LogStreamBuffer.Snapshot() {
		_, _ = c.Writer.Write([]byte(line + "\n"))
	}
	flusher.Flush()
	ch, cancel := global.LogStreamBuffer.Subscribe()
	defer cancel()
	ctx := c.Request.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case line := <-ch:
			_, _ = c.Writer.Write([]byte(line + "\n"))
			flusher.Flush()
		}
	}
}

func LoginViewHandler(c *gin.Context) {
	session := sessions.Default(c)
	crsfToken := util.RandString(10)
	session.Set("crsfToken", crsfToken)
	err := session.Save()
	if err != nil {
		log.Println(err.Error())
		c.HTML(http.StatusInternalServerError, "error.html", gin.H{
			"ErrMsg": err.Error(),
		})
		return
	}
	c.HTML(http.StatusOK, "login.html", gin.H{
		"Crsf": crsfToken,
	})
}

func LoginActionHandler(c *gin.Context) {
	session := sessions.Default(c)
	pass := c.PostForm("password")
	cfgPass, err := service.GetConfig("password")
	if err != nil {
		log.Println(err.Error())
		c.HTML(http.StatusInternalServerError, "error.html", gin.H{
			"ErrMsg": err.Error(),
		})
		return
	}
	// Check CSRF only when a session token exists. This avoids blocking login
	// when cookies are lost or the session secret changes.
	crsfToken := c.PostForm("crsf")
	sessionToken := ""
	if v := session.Get("crsfToken"); v != nil {
		switch t := v.(type) {
		case string:
			sessionToken = t
		case []byte:
			sessionToken = string(t)
		}
	}
	if sessionToken != "" && crsfToken != sessionToken {
		c.HTML(http.StatusOK, "error.html", gin.H{
			"ErrMsg": "Session expired. Please refresh the login page and try again.",
		})
		return
	}
	if pass == cfgPass {
		session.Set("logined", true)
		session.Delete("crsfToken")
		err = session.Save()
		if err != nil {
			log.Println(err.Error())
			c.HTML(http.StatusInternalServerError, "error.html", gin.H{
				"ErrMsg": err.Error(),
			})
			return
		}
		c.Redirect(http.StatusFound, "/")
	} else {
		c.HTML(http.StatusOK, "error.html", gin.H{
			"ErrMsg": "Password error!",
		})
	}
}

func LogoutHandler(c *gin.Context) {
	if sessions.Default(c).Get("logined") != true {
		c.Redirect(http.StatusFound, "/login")
	}
	session := sessions.Default(c)
	session.Delete("logined")
	err := session.Save()
	if err != nil {
		log.Println(err.Error())
		c.HTML(http.StatusInternalServerError, "error.html", gin.H{
			"ErrMsg": err.Error(),
		})
		return
	}
	c.Redirect(http.StatusFound, "/login")
}

func ChangePasswordHandler(c *gin.Context) {
	if sessions.Default(c).Get("logined") != true {
		c.Redirect(http.StatusFound, "/login")
	}
	pass := c.PostForm("password")
	pass2 := c.PostForm("password2")
	if pass != pass2 {
		c.HTML(http.StatusOK, "error.html", gin.H{
			"ErrMsg": "Password mismatch!",
		})
		return
	}
	err := service.SetConfig("password", pass)
	if err != nil {
		log.Println(err.Error())
		c.HTML(http.StatusInternalServerError, "error.html", gin.H{
			"ErrMsg": err.Error(),
		})
		return
	}
	LogoutHandler(c)
}
