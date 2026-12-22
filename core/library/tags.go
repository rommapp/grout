package library

import (
	"regexp"
	"strings"
)

var fileTagPattern = regexp.MustCompile(`\([^()]*\)|\[[^\[\]]*\]`)

var regionNames = map[string]bool{
	"world": true, "usa": true, "europe": true, "japan": true, "asia": true, "australia": true,
	"brazil": true, "canada": true, "china": true, "denmark": true, "finland": true, "france": true,
	"germany": true, "greece": true, "hong kong": true, "india": true, "italy": true, "korea": true,
	"latin america": true, "mexico": true, "netherlands": true, "norway": true, "poland": true,
	"portugal": true, "russia": true, "scandinavia": true, "spain": true, "sweden": true,
	"switzerland": true, "taiwan": true, "uk": true, "united kingdom": true,
	"u": true, "e": true, "j": true, "w": true, "ue": true, "ju": true, "je": true, "jue": true,
}

func FileTags(fileName string) []string {
	var tags []string
	for _, tag := range fileTagPattern.FindAllString(fileName, -1) {
		inner := strings.TrimSpace(tag[1 : len(tag)-1])
		if inner == "" || (tag[0] == '(' && isRegionTag(inner)) {
			continue
		}
		tags = append(tags, tag)
	}
	return tags
}

func isRegionTag(inner string) bool {
	for _, part := range strings.Split(inner, ",") {
		if !regionNames[strings.ToLower(strings.TrimSpace(part))] {
			return false
		}
	}
	return true
}
