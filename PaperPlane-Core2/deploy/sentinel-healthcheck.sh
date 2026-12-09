#!/bin/sh
set -eu
export REDISCLI_AUTH="$READER_REDIS_PASSWORD"
test "$(redis-cli -p 26379 --raw PING)" = PONG
redis-cli -p 26379 --raw SENTINEL CKQUORUM paperplane-reader | grep -q '^OK'
