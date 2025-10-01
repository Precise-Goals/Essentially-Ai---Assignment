-- 002_indexes.sql

-- reward_events(user_id, rewarded_at)
CREATE INDEX IF NOT EXISTS idx_reward_events_user_id_rewarded_at ON reward_events(user_id, rewarded_at);

-- prices(fetched_at)
CREATE INDEX IF NOT EXISTS idx_prices_fetched_at ON prices(fetched_at);


