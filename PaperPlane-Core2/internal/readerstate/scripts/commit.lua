local limit=tonumber(ARGV[2])
local retention=tonumber(ARGV[3])
local snapshot=tonumber(ARGV[4])
if now<snapshot or now-snapshot>500 then return 0 end
-- Validate the snapshot before any mutation.
for i=5,#ARGV,3 do
 local current=redis.call('HGET',KEYS[2],ARGV[i]) or ''
 if current~=ARGV[i+1] then return 0 end
end
local expired=redis.call('ZRANGEBYSCORE',KEYS[3],'-inf',now,'LIMIT',0,128)
for _,id in ipairs(expired) do
 redis.call('HDEL',KEYS[2],id);redis.call('ZREM',KEYS[3],id);count=count-1
end
redis.call('HSET',KEYS[1],'count',count)
local added=0
for i=5,#ARGV,3 do
 if redis.call('HEXISTS',KEYS[2],ARGV[i])==0 and ARGV[i+2]~='' then added=added+1 end
end
if count+added>limit then return redis.error_reply('STATE_CAPACITY') end
for i=5,#ARGV,3 do
 if ARGV[i+2]~='' then
  redis.call('HSET',KEYS[2],ARGV[i],ARGV[i+2])
  redis.call('ZADD',KEYS[3],now+retention,ARGV[i])
 end
end
redis.call('HSET',KEYS[1],'count',count+added)
return 1
