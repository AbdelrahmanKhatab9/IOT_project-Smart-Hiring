-- Atomically append a change-feed entry.
-- KEYS[1]: job:{job_id}:seq   KEYS[2]: job:{job_id}:changes
-- ARGV[1]: change type        ARGV[2]: payload JSON   ARGV[3]: RFC3339 timestamp
-- Returns the new sequence number.
local seq = redis.call('INCR', KEYS[1])
redis.call('XADD', KEYS[2], seq .. '-0',
  'type', ARGV[1], 'payload', ARGV[2], 'ts', ARGV[3])
return seq
