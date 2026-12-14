package main

import (
	"bufio"
	"io"
	"os"
	"strconv"
	"strings"
)

// routeTables are the kernel's IPv4 and IPv6 routing tables.
var routeTables = []string{"/proc/net/route", "/proc/net/ipv6_route"}

// onNetwork reports whether the device is connected to a network, by looking
// for a default route. It only reads the kernel's tables, so with Wi-Fi off or
// not joined the game starts at once, without waiting on any request.
//
// When no table can be read it answers true, leaving the server check to
// decide.
func onNetwork() bool {
	readAny := false
	for _, path := range routeTables {
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		readAny = true
		found := hasDefaultRoute(f, strings.HasSuffix(path, "ipv6_route"))
		f.Close()
		if found {
			return true
		}
	}
	return !readAny
}

// hasDefaultRoute reports whether a routing table, in /proc/net/route or
// /proc/net/ipv6_route format, holds a usable default route. Loopback is left
// out: the kernel keeps an unreachable IPv6 default there even offline.
func hasDefaultRoute(r io.Reader, ipv6 bool) bool {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())

		var iface, dest, mask, flags string
		if ipv6 {
			// dest prefixlen src srcprefixlen nexthop metric refcnt use flags iface
			if len(fields) < 10 {
				continue
			}
			dest, mask, flags, iface = fields[0], fields[1], fields[8], fields[9]
		} else {
			// Iface Destination Gateway Flags RefCnt Use Metric Mask ...
			if len(fields) < 8 || fields[0] == "Iface" {
				continue
			}
			iface, dest, flags, mask = fields[0], fields[1], fields[3], fields[7]
		}

		if iface == "lo" || strings.Trim(dest, "0") != "" || strings.Trim(mask, "0") != "" {
			continue
		}
		if f, err := strconv.ParseUint(flags, 16, 32); err == nil && f&routeUp != 0 {
			return true
		}
	}
	return false
}

// routeUp is RTF_UP: the route is usable.
const routeUp = 0x1
