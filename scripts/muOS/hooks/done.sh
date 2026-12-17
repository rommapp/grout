#!/bin/sh
# muOS runs this after a game exits: done.sh NAME CORE ROM
exec "$(dirname "$0")/sync.sh" after "$3"
