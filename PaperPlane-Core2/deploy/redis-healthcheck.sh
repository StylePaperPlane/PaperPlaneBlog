#!/bin/sh
set -eu
export REDISCLI_AUTH="$READER_REDIS_PASSWORD"
test "$(redis-cli --raw PING)" = PONG
