-- KEYS[1]: dedup:job:{job_id}:email:{email}
-- ARGV[1]: expected value "PENDING:{token}"
local current = redis.call("GET", KEYS[1])
if current == ARGV[1] then
    return redis.call("DEL", KEYS[1])
end
return 0