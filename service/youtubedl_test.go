package service

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeYoutubeURL(t *testing.T) {
	input := " \t`\"https://www.youtube.com/watch?v=abc123\"`\n"
	got := NormalizeYoutubeURL(input)
	want := "https://www.youtube.com/watch?v=abc123"
	if got != want {
		t.Fatalf("NormalizeYoutubeURL() = %q, want %q", got, want)
	}
}

func TestSplitArgsKeepsQuotedExtractorArgs(t *testing.T) {
	args := splitArgs(`--js-runtimes deno --extractor-args 'youtube:player-client=web' --add-header "User-Agent: Test UA" -f b -g {url}`)
	if len(args) != 10 {
		t.Fatalf("splitArgs() returned %d args, want 10: %#v", len(args), args)
	}
	if args[2] != "--extractor-args" || args[3] != "youtube:player-client=web" {
		t.Fatalf("splitArgs() did not preserve extractor args: %#v", args)
	}
	if args[4] != "--add-header" || args[5] != "User-Agent: Test UA" {
		t.Fatalf("splitArgs() did not preserve header arg: %#v", args)
	}
}

func TestBuildYtdlErrorForBotCheck(t *testing.T) {
	err := buildYtdlError(errors.New("exit status 1"), []byte("ERROR: Sign in to confirm you're not a bot"))
	if err == nil {
		t.Fatal("buildYtdlError() returned nil")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "cookies or visitor data") {
		t.Fatalf("buildYtdlError() = %q, want cookies hint", err.Error())
	}
}

func TestShouldRetryAfterFormatFailure(t *testing.T) {
	formatErr := []byte("ERROR: [youtube] abc123: Requested format is not available. Use --list-formats for a list of available formats")
	cases := []struct {
		name   string
		args   []string
		stderr []byte
		want   bool
	}{
		{"format error without player-client", []string{"-f", "b", "-g", "{url}"}, formatErr, true},
		{"no formats without player-client", []string{"-f", "b", "-g", "{url}"}, []byte("ERROR: No video formats found!"), true},
		{"player-client already configured", []string{"--extractor-args", "youtube:player-client=tv", "-f", "b"}, formatErr, false},
		{"player-client in equals form", []string{"--extractor-args=youtube:player-client=tv", "-f", "b"}, formatErr, false},
		{"player_client in underscore form", []string{"--extractor-args", "youtube:player_client=tv", "-f", "b"}, formatErr, false},
		{"unrelated error", []string{"-f", "b"}, []byte("ERROR: Video unavailable"), false},
	}
	for _, tc := range cases {
		if got := shouldRetryAfterFormatFailure(tc.args, tc.stderr); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestWithAndroidClientArgs(t *testing.T) {
	got := withAndroidClientArgs([]string{"-f", "b", "-g", "https://example.com/watch?v=x"})
	want := []string{"--extractor-args", "youtube:player-client=android", "-f", "b", "-g", "https://example.com/watch?v=x"}
	if len(got) != len(want) {
		t.Fatalf("withAndroidClientArgs() = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("withAndroidClientArgs()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestWithAndroidClientArgsDropsCookieOptions(t *testing.T) {
	args := []string{
		"--js-runtimes", "deno",
		"-f", "b", "-g", "{url}",
		"--cookies", "data/cookies.txt",
		"--add-header", "User-Agent: Test UA",
		"--cookies-from-browser=chrome",
	}
	got := withAndroidClientArgs(args)
	for i, arg := range got {
		if arg == "--cookies" || arg == "--cookies-from-browser" ||
			strings.HasPrefix(arg, "--cookies=") || strings.HasPrefix(arg, "--cookies-from-browser=") {
			t.Fatalf("cookie option leaked into retry args at %d: %#v", i, got)
		}
		if arg == "data/cookies.txt" {
			t.Fatalf("cookie value leaked into retry args: %#v", got)
		}
	}
	// Non-cookie options (including option values that follow) must survive.
	for _, keep := range []string{"deno", "-f", "b", "-g", "{url}", "--add-header", "User-Agent: Test UA"} {
		found := false
		for _, arg := range got {
			if arg == keep {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("withAndroidClientArgs() dropped %q: %#v", keep, got)
		}
	}
	if got[0] != "--extractor-args" || got[1] != "youtube:player-client=android" {
		t.Fatalf("withAndroidClientArgs() missing android client args: %#v", got)
	}
}

func TestHasCookieOption(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want bool
	}{
		{"cookies option", []string{"--cookies", "data/cookies.txt"}, true},
		{"cookies equals form", []string{"--cookies=data/cookies.txt"}, true},
		{"cookies from browser", []string{"--cookies-from-browser", "chrome"}, true},
		{"cookies from browser equals form", []string{"--cookies-from-browser=chrome"}, true},
		{"no cookies", []string{"-f", "b", "-g", "{url}"}, false},
		{"cookie value alone", []string{"data/cookies.txt"}, false},
	}
	for _, tc := range cases {
		if got := hasCookieOption(tc.args); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestWithMuxedClientArgsKeepsCookies(t *testing.T) {
	args := []string{
		"--js-runtimes", "node",
		"-f", "b", "-g", "{url}",
		"--cookies", "data/cookies.txt",
	}
	got := withMuxedClientArgs(args)
	if len(got) != len(args)+2 {
		t.Fatalf("withMuxedClientArgs() = %#v, want %d args", got, len(args)+2)
	}
	if got[0] != "--extractor-args" || got[1] != "youtube:player-client=mweb" {
		t.Fatalf("withMuxedClientArgs() missing mweb client args: %#v", got)
	}
	// Cookies must be preserved so the retry stays authenticated.
	for i := range args {
		if got[i+2] != args[i] {
			t.Fatalf("withMuxedClientArgs()[%d] = %q, want %q", i+2, got[i+2], args[i])
		}
	}
}

func TestYtdlRetryArgs(t *testing.T) {
	base := []string{"-f", "b", "-g", "{url}"}

	withCookies := ytdlRetryArgs(append(append([]string{}, base...), "--cookies", "data/cookies.txt"))
	if len(withCookies) != 2 {
		t.Fatalf("ytdlRetryArgs() with cookies returned %d plans, want 2: %#v", len(withCookies), withCookies)
	}
	if withCookies[0][1] != "youtube:player-client=mweb" {
		t.Fatalf("first retry = %q, want mweb: %#v", withCookies[0][1], withCookies[0])
	}
	if !hasCookieOption(withCookies[0]) {
		t.Fatalf("mweb retry dropped cookies: %#v", withCookies[0])
	}
	if withCookies[1][1] != "youtube:player-client=android" {
		t.Fatalf("second retry = %q, want android: %#v", withCookies[1][1], withCookies[1])
	}
	if hasCookieOption(withCookies[1]) {
		t.Fatalf("android retry kept cookies: %#v", withCookies[1])
	}

	withoutCookies := ytdlRetryArgs(base)
	if len(withoutCookies) != 1 {
		t.Fatalf("ytdlRetryArgs() without cookies returned %d plans, want 1: %#v", len(withoutCookies), withoutCookies)
	}
	if withoutCookies[0][1] != "youtube:player-client=android" {
		t.Fatalf("only retry = %q, want android: %#v", withoutCookies[0][1], withoutCookies[0])
	}
}

func TestFormatUnavailable(t *testing.T) {
	cases := []struct {
		name   string
		stderr []byte
		want   bool
	}{
		{"requested format", []byte("ERROR: Requested format is not available"), true},
		{"no video formats", []byte("ERROR: No video formats found!"), true},
		{"bot check", []byte("ERROR: Sign in to confirm you're not a bot"), false},
		{"empty", nil, false},
	}
	for _, tc := range cases {
		if got := formatUnavailable(tc.stderr); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
