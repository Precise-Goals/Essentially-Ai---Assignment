-- 001_init.sql

-- users
CREATE TABLE IF NOT EXISTS users (
  id UUID PRIMARY KEY,
  email TEXT,
  created_at TIMESTAMP
);

-- journal_entries
CREATE TABLE IF NOT EXISTS journal_entries (
  id UUID PRIMARY KEY,
  created_at TIMESTAMP,
  description TEXT
);

-- reward_events
CREATE TABLE IF NOT EXISTS reward_events (
  id UUID PRIMARY KEY,
  user_id UUID REFERENCES users(id),
  symbol TEXT,
  quantity NUMERIC(18,6),
  external_id TEXT,
  reason TEXT,
  cost_in_inr NUMERIC(18,4),
  journal_id UUID,
  rewarded_at TIMESTAMP,
  reversed BOOLEAN DEFAULT FALSE
);

-- unique constraint on external_id
CREATE UNIQUE INDEX IF NOT EXISTS reward_events_external_id_key ON reward_events (external_id);

-- ledger_postings
CREATE TABLE IF NOT EXISTS ledger_postings (
  id UUID PRIMARY KEY,
  journal_id UUID REFERENCES journal_entries(id),
  account TEXT,
  amount_in_inr NUMERIC(18,4),
  quantity NUMERIC(18,6),
  symbol TEXT
);

-- holdings
CREATE TABLE IF NOT EXISTS holdings (
  user_id UUID,
  symbol TEXT,
  quantity NUMERIC(18,6),
  PRIMARY KEY (user_id, symbol)
);

-- prices
CREATE TABLE IF NOT EXISTS prices (
  symbol TEXT PRIMARY KEY,
  price_inr NUMERIC(18,4),
  fetched_at TIMESTAMP
);

-- corporate_actions
CREATE TABLE IF NOT EXISTS corporate_actions (
  id UUID PRIMARY KEY,
  symbol TEXT,
  action_type TEXT,
  multiplier NUMERIC(18,6),
  effective_date DATE
);


