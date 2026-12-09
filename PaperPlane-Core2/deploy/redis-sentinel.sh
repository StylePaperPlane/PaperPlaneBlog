#!/bin/sh
set -eu
test "${#READER_REDIS_PASSWORD}" -ge 32
case "$READER_REDIS_PASSWORD" in *[!A-Za-z0-9+/=]*) exit 1;; esac
umask 077
if [ ! -f /data/sentinel.conf ]; then
  cat > /data/sentinel.conf <<EOF
port 26379
bind 0.0.0.0
protected-mode yes
requirepass "$READER_REDIS_PASSWORD"
dir /data
sentinel monitor paperplane-reader $READER_INITIAL_PRIMARY 6379 2
sentinel auth-pass paperplane-reader "$READER_REDIS_PASSWORD"
sentinel down-after-milliseconds paperplane-reader 3000
sentinel failover-timeout paperplane-reader 20000
sentinel parallel-syncs paperplane-reader 1
sentinel announce-ip $READER_NODE_ADDRESS
sentinel announce-port 26379
EOF
fi
# Sentinel rewrites its topology and epoch. Never regenerate this on restart.
chown redis:redis /data /data/sentinel.conf
exec /bin/setpriv --reuid redis --regid redis --clear-groups --nnp \
  --inh-caps=-all --ambient-caps=-all --bounding-set=-all \
  /usr/local/bin/redis-server /data/sentinel.conf --sentinel
