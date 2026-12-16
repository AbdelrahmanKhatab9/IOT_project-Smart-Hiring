-- Atomically apply one score result.
-- KEYS: 1 app:{app_id}:score  2 job:{id}:leaderboard  3 job:{id}:knocked_out
--       4 job:{id}:counters   5 job:{id}:histogram    6 job:{id}:seq
--       7 job:{id}:changes    8 app:{app_id} (JSON cache, invalidated)
-- ARGV: 1 app_id  2 job_version  3 score  4 knocked_out (0/1)
--       5 applied_at (unix ms)  6 breakdown JSON  7 max_score  8 top_n
--       9 force (0/1) - allow re-applying the same version (manual rescore)
-- Returns the new change sequence, or 0 if the result is stale or a redelivery.
local state, board, koBoard, counters, hist, seqKey, changes, appCache = unpack(KEYS)
local id, version, score = ARGV[1], tonumber(ARGV[2]), tonumber(ARGV[3])
local knocked, maxScore = ARGV[4] == '1', tonumber(ARGV[7])
local force = ARGV[9] == '1'

local old = redis.call('HMGET', state, 'score_version', 'score', 'knocked_out')
local oldVersion = tonumber(old[1])
if oldVersion and version < oldVersion then return 0 end
if not force and oldVersion and version == oldVersion then return 0 end

-- 10 equal buckets; the max score falls in the last one.
local function bucket(s)
  return math.max(0, math.min(9, math.floor(s * 10 / maxScore)))
end

if oldVersion then
  redis.call('HINCRBY', hist, bucket(tonumber(old[2])), -1)
  if old[3] == '1' then redis.call('HINCRBY', counters, 'knocked_out', -1) end
else
  redis.call('HINCRBY', counters, 'scored', 1)
end
redis.call('HINCRBY', hist, bucket(score), 1)
if knocked then redis.call('HINCRBY', counters, 'knocked_out', 1) end

-- Ascending order = score desc, applied_at asc, app_id asc.
local member = string.format('%013.0f', tonumber(ARGV[5])) .. ':' .. id
redis.call('ZREM', knocked and board or koBoard, member)
redis.call('ZADD', knocked and koBoard or board, -math.floor(score * 100 + 0.5), member)

redis.call('HSET', state, 'score', ARGV[3], 'score_version', ARGV[2],
  'knocked_out', ARGV[4], 'breakdown', ARGV[6])
redis.call('DEL', appCache)

local top = {}
for _, m in ipairs(redis.call('ZRANGE', board, 0, tonumber(ARGV[8]) - 1)) do
  top[#top + 1] = string.sub(m, 15)
end

local seq = redis.call('INCR', seqKey)
redis.call('XADD', changes, seq .. '-0',
  'type', 'SCORED', 'application_id', id, 'score', ARGV[3],
  'job_version', ARGV[2], 'top', table.concat(top, ','))
return seq