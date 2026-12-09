for i=4,#KEYS do
 local kind=redis.call('TYPE',KEYS[i]).ok
 if kind~='none' and kind~='zset' then return redis.error_reply('STATE_INTEGRITY') end
end
for i=4,#KEYS do
 redis.call('ZREM',KEYS[i],ARGV[2])
 if redis.call('ZCARD',KEYS[i])==0 then redis.call('DEL',KEYS[i]) end
end
return 1
