local token=ARGV[2]
local ttl=tonumber(ARGV[3])
for i=4,#KEYS do
 local kind=redis.call('TYPE',KEYS[i]).ok
 if kind~='none' and kind~='zset' then return redis.error_reply('STATE_INTEGRITY') end
end
for i=4,#KEYS do
 redis.call('ZREMRANGEBYSCORE',KEYS[i],'-inf',now)
 if redis.call('ZCARD',KEYS[i])>=tonumber(ARGV[i]) then return 0 end
end
for i=4,#KEYS do
 redis.call('ZADD',KEYS[i],now+ttl,token)
 redis.call('PEXPIRE',KEYS[i],ttl+1000)
end
return 1
