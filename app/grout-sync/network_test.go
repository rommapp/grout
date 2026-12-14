package main

import (
	"strings"
	"testing"
)

const ipv4Header = "Iface\tDestination\tGateway \tFlags\tRefCnt\tUse\tMetric\tMask\t\tMTU\tWindow\tIRTT\n"

func TestHasDefaultRoute_IPv4(t *testing.T) {
	cases := map[string]struct {
		table string
		want  bool
	}{
		"joined to wifi": {
			ipv4Header +
				"wlan0\t00000000\t0101A8C0\t0003\t0\t0\t600\t00000000\t0\t0\t0\n" +
				"wlan0\t0001A8C0\t00000000\t0001\t0\t0\t600\t00FFFFFF\t0\t0\t0\n",
			true,
		},
		"only the local subnet": {
			ipv4Header + "wlan0\t0001A8C0\t00000000\t0001\t0\t0\t600\t00FFFFFF\t0\t0\t0\n",
			false,
		},
		"wifi off": {ipv4Header, false},
		"default route down": {
			ipv4Header + "wlan0\t00000000\t0101A8C0\t0002\t0\t0\t600\t00000000\t0\t0\t0\n",
			false,
		},
	}

	for name, tc := range cases {
		if got := hasDefaultRoute(strings.NewReader(tc.table), false); got != tc.want {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}
}

func TestHasDefaultRoute_IPv6(t *testing.T) {
	zero := strings.Repeat("0", 32)
	unreachableOnLo := zero + " 00 " + zero + " 00 " + zero + " ffffffff 00000001 00000000 00200200       lo\n"
	viaWifi := zero + " 00 " + zero + " 00 fe800000000000000000000000000001 00000400 00000001 00000000 00450003    wlan0\n"

	if hasDefaultRoute(strings.NewReader(unreachableOnLo), true) {
		t.Error("counted the loopback unreachable route as a network")
	}
	if !hasDefaultRoute(strings.NewReader(unreachableOnLo+viaWifi), true) {
		t.Error("missed the default route over wifi")
	}
}
