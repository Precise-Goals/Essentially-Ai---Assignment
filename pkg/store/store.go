package store

import (
    "context"
    "database/sql"
    "fmt"
    "strings"
    "time"

    "github.com/google/uuid"
    "github.com/sirupsen/logrus"

    "stocky-assignment/pkg/models"
)

type Store struct {
    db *sql.DB
}

func New(db *sql.DB) *Store {
    return &Store{db: db}
}

// InsertRewardEvent inserts a reward event and a corresponding journal entry.
// Returns reward_event.id and journal_entries.id
func (s *Store) InsertRewardEvent(ctx context.Context, event models.RewardEvent) (uuid.UUID, uuid.UUID, error) {
    tx, err := s.db.BeginTx(ctx, nil)
    if err != nil {
        return uuid.Nil, uuid.Nil, err
    }
    defer func() {
        if err != nil {
            _ = tx.Rollback()
        }
    }()

    journalID := uuid.New()
    rewardID := uuid.New()

    // Create journal entry
    jStmt, err := tx.PrepareContext(ctx, `INSERT INTO journal_entries (id, created_at, description) VALUES ($1, $2, $3)`) 
    if err != nil { return uuid.Nil, uuid.Nil, err }
    defer jStmt.Close()
    if _, err = jStmt.ExecContext(ctx, journalID, time.Now().UTC(), fmt.Sprintf("Reward for %s", event.Symbol)); err != nil {
        return uuid.Nil, uuid.Nil, err
    }

    // Insert reward event
    rStmt, err := tx.PrepareContext(ctx, `INSERT INTO reward_events (id, user_id, symbol, quantity, external_id, reason, cost_in_inr, journal_id, rewarded_at, reversed) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`) 
    if err != nil { return uuid.Nil, uuid.Nil, err }
    defer rStmt.Close()
    if _, err = rStmt.ExecContext(ctx, rewardID, event.UserID, event.Symbol, event.Quantity, event.ExternalID, event.Reason, event.CostInINR, journalID, event.RewardedAt, event.Reversed); err != nil {
        return uuid.Nil, uuid.Nil, err
    }

    if err = tx.Commit(); err != nil {
        return uuid.Nil, uuid.Nil, err
    }

    logrus.WithFields(logrus.Fields{"reward_id": rewardID, "journal_id": journalID}).Info("reward event inserted")
    return rewardID, journalID, nil
}

// GetTodayRewards fetches rewards for a user for today (UTC)
func (s *Store) GetTodayRewards(ctx context.Context, userID uuid.UUID) ([]models.RewardEvent, error) {
    start := time.Now().UTC().Truncate(24 * time.Hour)
    end := start.Add(24 * time.Hour)

    stmt, err := s.db.PrepareContext(ctx, `SELECT id, user_id, symbol, quantity, external_id, reason, cost_in_inr, journal_id, rewarded_at, reversed FROM reward_events WHERE user_id=$1 AND rewarded_at >= $2 AND rewarded_at < $3`)
    if err != nil { return nil, err }
    defer stmt.Close()

    rows, err := stmt.QueryContext(ctx, userID, start, end)
    if err != nil { return nil, err }
    defer rows.Close()

    var results []models.RewardEvent
    for rows.Next() {
        var r models.RewardEvent
        if err := rows.Scan(&r.ID, &r.UserID, &r.Symbol, &r.Quantity, &r.ExternalID, &r.Reason, &r.CostInINR, &r.JournalID, &r.RewardedAt, &r.Reversed); err != nil {
            return nil, err
        }
        results = append(results, r)
    }
    return results, rows.Err()
}

// GetHoldings returns holdings for a user
func (s *Store) GetHoldings(ctx context.Context, userID uuid.UUID) ([]models.Holding, error) {
    stmt, err := s.db.PrepareContext(ctx, `SELECT user_id, symbol, quantity FROM holdings WHERE user_id=$1`)
    if err != nil { return nil, err }
    defer stmt.Close()

    rows, err := stmt.QueryContext(ctx, userID)
    if err != nil { return nil, err }
    defer rows.Close()

    var results []models.Holding
    for rows.Next() {
        var h models.Holding
        if err := rows.Scan(&h.UserID, &h.Symbol, &h.Quantity); err != nil {
            return nil, err
        }
        results = append(results, h)
    }
    return results, rows.Err()
}

// UpsertPrice inserts or updates a price for a symbol
func (s *Store) UpsertPrice(ctx context.Context, symbol string, price float64, fetchedAt time.Time) error {
    stmt, err := s.db.PrepareContext(ctx, `INSERT INTO prices (symbol, price_inr, fetched_at) VALUES ($1, $2, $3)
                                            ON CONFLICT (symbol) DO UPDATE SET price_inr = EXCLUDED.price_inr, fetched_at = EXCLUDED.fetched_at`)
    if err != nil { return err }
    defer stmt.Close()
    _, err = stmt.ExecContext(ctx, symbol, price, fetchedAt)
    return err
}

// GetLatestPrices returns the latest known prices for a list of symbols
func (s *Store) GetLatestPrices(ctx context.Context, symbols []string) (map[string]float64, error) {
    if len(symbols) == 0 {
        return map[string]float64{}, nil
    }
    // Build a parameterized IN clause safely
    placeholders := make([]string, len(symbols))
    args := make([]interface{}, len(symbols))
    for i, sym := range symbols {
        placeholders[i] = fmt.Sprintf("$%d", i+1)
        args[i] = sym
    }
    query := fmt.Sprintf("SELECT symbol, price_inr FROM prices WHERE symbol IN (%s)", strings.Join(placeholders, ","))

    stmt, err := s.db.PrepareContext(ctx, query)
    if err != nil { return nil, err }
    defer stmt.Close()

    rows, err := stmt.QueryContext(ctx, args...)
    if err != nil { return nil, err }
    defer rows.Close()

    out := make(map[string]float64, len(symbols))
    for rows.Next() {
        var symbol string
        var price float64
        if err := rows.Scan(&symbol, &price); err != nil {
            return nil, err
        }
        out[symbol] = price
    }
    return out, rows.Err()
}


