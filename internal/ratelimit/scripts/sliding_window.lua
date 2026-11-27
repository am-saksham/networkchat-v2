-- Sliding-window rate limiter using a sorted set of millisecond timestamps.
-- KEYS[1]: ratelimit:{user_id}:{action}
-- ARGV[1]: max_count
-- ARGV[2]: window_seconds
-- ARGV[3]: now_ms
-- ARGV[4]: unique_member
local key = KEYS[1]
local max_count = tonumber(ARGV[1])
local window_sec = tonumber(ARGV[2])
local now_ms = tonumber(ARGV[3])
local member = ARGV[4]

redis.call('ZREMRANGEBYSCORE', key, 0, now_ms - window_sec * 1000)
local count = redis.call('ZCARD', key)

if count < max_count then
    redis.call('ZADD', key, now_ms, member)
    redis.call('EXPIRE', key, window_sec)
    return 1
end
return 0
