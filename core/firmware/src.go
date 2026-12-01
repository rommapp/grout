package firmware

import (
	"regexp"
	"strings"
)

const otherRepoHost = "github.com/"

var otherRepoSrc = regexp.MustCompile(`^(github\.com/[^/@]+/[^/@]+)@([^/]+)/(.+)$`)

func SplitSrc(src string) (repo, ref, file string, ok bool) {
	m := otherRepoSrc.FindStringSubmatch(src)
	if m == nil {
		return "", "", "", false
	}
	return m[1], m[2], m[3], true
}

func otherRepo(src string) bool {
	return strings.HasPrefix(src, otherRepoHost)
}
