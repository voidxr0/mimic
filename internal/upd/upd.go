// Package upd is the version arithmetic behind the panel's update button.
//
// It is pure Go so the comparison rules can be tested on any machine, while the
// downloading and swapping stay in the Windows build.
package upd

import (
	"regexp"
	"strconv"
	"strings"
)

// ReleasePrefix is the only place the updater will fetch a binary from.
const ReleasePrefix = "https://github.com/voidxr0/mimic/raw/"

// ReleasesLatest redirects to the newest tag.
const ReleasesLatest = "https://github.com/voidxr0/mimic/releases/latest"

// PageURL is the human-facing release page.
func PageURL(tag string) string {
	return "https://github.com/voidxr0/mimic/releases/tag/" + tag
}

// TagFromURL reads the tag out of a .../releases/tag/v1.2.3 redirect.
func TagFromURL(raw string) string {
	const marker = "/releases/tag/"
	at := strings.Index(raw, marker)
	if at < 0 {
		return ""
	}
	tag := raw[at+len(marker):]
	if cut := strings.IndexAny(tag, "?#"); cut >= 0 {
		tag = tag[:cut]
	}
	if cut := strings.Index(tag, "/"); cut >= 0 {
		tag = tag[:cut]
	}
	return strings.TrimSpace(tag)
}

// ExeURL is where each release keeps the Windows binary.
func ExeURL(tag string) string {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return ""
	}
	return ReleasePrefix + tag + "/dist/mimic.exe"
}

var numberRE = regexp.MustCompile(`\d+`)

// parts turns "v1.2.3", "1.2.3-4-gabc" or "2" into its numbers.
func parts(version string) []int {
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	if cut := strings.IndexAny(version, "-+ "); cut >= 0 {
		version = version[:cut]
	}
	var out []int
	for _, match := range numberRE.FindAllString(version, -1) {
		if n, err := strconv.Atoi(match); err == nil {
			out = append(out, n)
		}
	}
	return out
}

// Newer reports whether latest is a later version than current. A build without
// a version (a plain `go build`, or "dev") counts as older than any release, so
// the button offers the update rather than claiming to be current.
func Newer(current, latest string) bool {
	next := parts(latest)
	if len(next) == 0 {
		return false
	}
	have := parts(current)
	for i := 0; i < len(next) || i < len(have); i++ {
		var a, b int
		if i < len(have) {
			a = have[i]
		}
		if i < len(next) {
			b = next[i]
		}
		if a != b {
			return b > a
		}
	}
	return false
}
