#!/bin/sh
set -eu
test "${#READER_REDIS_PASSWORD}" -ge 32
case "$READER_REDIS_PASSWORD" in *[!A-Za-z0-9+/=]*) exit 1;; esac
case "$READER_REDIS_MODE" in
  sentinel) minimum_replicas=1;;
  standalone) minimum_replicas=0;;
  *) exit 1;;
esac
umask 077
if [ ! -f /data/redis.conf ]; then
  # Existing data without its role configuration requires operator recovery.
  test ! -d /data/appendonlydir
  cat > /data/redis.conf <<EOF
bind 0.0.0.0
protected-mode yes
dir /data
requirepass "$READER_REDIS_PASSWORD"
masterauth "$READER_REDIS_PASSWORD"
appendonly yes
appendfsync always
aof-load-truncated no
maxmemory 256mb
maxmemory-policy noeviction
save ""
min-replicas-to-write $minimum_replicas
min-replicas-max-lag 1
replica-announce-ip $READER_NODE_ADDRESS
replica-announce-port 6379
EOF
  if [ "$READER_REDIS_MODE" = sentinel ] && [ "$READER_NODE_ADDRESS" != "$READER_INITIAL_PRIMARY" ]; then
    printf 'replicaof %s 6379\n' "$READER_INITIAL_PRIMARY" >> /data/redis.conf
  fi
  printf '%s\n' "$READER_REDIS_MODE" > /data/topology-mode
fi
# A topology change requires explicit state/role migration, never automatic reset.
test "$(cat /data/topology-mode)" = "$READER_REDIS_MODE"
# CONFIG REWRITE from Sentinel persists the current role here, not in arguments.
chown redis:redis /data /data/redis.conf /data/topology-mode
# Start the pinned server directly: Redis 8's image wrapper appends optional
# modules on every start, duplicating CONFIG REWRITE's persisted loadmodule
# directives after Sentinel changes roles. This store uses core types only.
exec /bin/setpriv --reuid redis --regid redis --clear-groups --nnp \
  --inh-caps=-all --ambient-caps=-all --bounding-set=-all \
  /usr/local/bin/redis-server /data/redis.conf
