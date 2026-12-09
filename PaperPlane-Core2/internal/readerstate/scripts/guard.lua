if redis.call('HGET',KEYS[1],'identity') ~= ARGV[1] then return redis.error_reply('STATE_IDENTITY') end
local count = tonumber(redis.call('HGET',KEYS[1],'count'))
if not count or count ~= redis.call('HLEN',KEYS[2]) or count ~= redis.call('ZCARD',KEYS[3]) then return redis.error_reply('STATE_INTEGRITY') end
local clock = redis.call('TIME')
local now = tonumber(clock[1])*1000+math.floor(tonumber(clock[2])/1000)
