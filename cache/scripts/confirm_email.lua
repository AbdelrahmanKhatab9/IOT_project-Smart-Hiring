-- KEYS[1]: dedup:job:{job_id}:email:{email}
-- ARGV[1]: expected value "PENDING:{token}"
-- ARGV[2]: confirmed value "CONFIRMED:{application_id}"
local current = redis.call("GET", KEYS[1])
if current == ARGV[1] then
    redis.call("SET", KEYS[1], ARGV[2])
    return 1
end
return 0