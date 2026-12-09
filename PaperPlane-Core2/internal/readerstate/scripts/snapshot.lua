-- Read-only: expiry mutation belongs to the guarded commit.
local result={now}
for i=2,#ARGV do
 local id=ARGV[i]
 local expiry=redis.call('ZSCORE',KEYS[3],id)
 local raw=redis.call('HGET',KEYS[2],id)
 if (expiry and not raw) or (raw and not expiry) then return redis.error_reply('STATE_INTEGRITY') end
 result[#result+1]=raw or ''
end
return result
