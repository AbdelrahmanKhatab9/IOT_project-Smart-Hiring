-- KEYS[1]: dedup:job:{job_id}:email:{email}
-- ARGV[1]: PENDING:{token}
-- ARGV[2]: TTL in seconds (e.g., 300)
local res = redis.call("SET", KEYS[1], ARGV[1], "NX", "EX", tonumber(ARGV[2]))
if res then
    return 1
end
return 0