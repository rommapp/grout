#!/bin/sh
# muOS runs this before a game starts: prep.sh NAME CORE ROM
exec "$(dirname "$0")/sync.sh" before "$3"
