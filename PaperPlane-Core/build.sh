#!/bin/sh
set -eu
cd "$(dirname "$0")"
./mvnw -B -ntp verify
