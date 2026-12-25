#!/bin/sh

if [ $# -lt 1 ] || [ $# -gt 2 ]; then
	echo "usage: battery-log.sh <out.csv> [interval_seconds]" >&2
	exit 1
fi

out=$1
interval=${2:-60}

supply=
for dir in /sys/class/power_supply/*; do
	if [ -f "$dir/capacity" ]; then
		supply=$dir
		break
	fi
done
if [ -z "$supply" ]; then
	echo "battery-log.sh: no power supply reports a capacity" >&2
	exit 1
fi

if [ ! -s "$out" ]; then
	echo "unix_time,capacity,voltage_now" >"$out" || exit 1
fi

while :; do
	capacity=$(cat "$supply/capacity" 2>/dev/null)
	voltage=$(cat "$supply/voltage_now" 2>/dev/null)
	echo "$(date +%s),$capacity,$voltage" >>"$out" || exit 1
	sleep "$interval" || exit 1
done
