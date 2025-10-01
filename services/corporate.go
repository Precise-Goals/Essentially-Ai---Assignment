package services

import (
    "context"
    "database/sql"
    "fmt"
    "time"

    "github.com/google/uuid"
    "github.com/sirupsen/logrus"
)

type CorporateService struct {
    db *sql.DB
}

func NewCorporateService(db *sql.DB) *CorporateService {
    return &CorporateService{db: db}
}

// ApplySplit applies a split multiplier (e.g., 0.5 for 2-for-1) to holdings and records journals.
func (s *CorporateService) ApplySplit(ctx context.Context, symbol string, multiplier float64, effectiveDate time.Time) (uuid.UUID, error) {
    tx, err := s.db.BeginTx(ctx, nil)
    if err != nil { return uuid.Nil, err }
    defer func(){ if err != nil { _ = tx.Rollback() } }()

    actionID := uuid.New()
    if _, err = tx.ExecContext(ctx, `INSERT INTO corporate_actions (id, symbol, action_type, multiplier, effective_date) VALUES ($1,$2,$3,$4,$5)`,
        actionID, symbol, "split", multiplier, effectiveDate); err != nil {
        return uuid.Nil, err
    }

    // Fetch all holdings for symbol
    rows, err := tx.QueryContext(ctx, `SELECT user_id, quantity FROM holdings WHERE symbol=$1`, symbol)
    if err != nil { return uuid.Nil, err }
    defer rows.Close()

    // Prepare journal/posting statements
    jStmt, err := tx.PrepareContext(ctx, `INSERT INTO journal_entries (id, created_at, description) VALUES ($1,$2,$3)`)
    if err != nil { return uuid.Nil, err }
    defer jStmt.Close()
    pStmt, err := tx.PrepareContext(ctx, `INSERT INTO ledger_postings (id, journal_id, account, amount_in_inr, quantity, symbol) VALUES ($1,$2,$3,$4,$5,$6)`)
    if err != nil { return uuid.Nil, err }
    defer pStmt.Close()

    for rows.Next() {
        var userID uuid.UUID
        var qty float64
        if err := rows.Scan(&userID, &qty); err != nil { return uuid.Nil, err }
        if qty == 0 { continue }

        newQty := qty / multiplier
        deltaQty := newQty - qty

        // Journal per user to record split quantity change
        journalID := uuid.New()
        if _, err = jStmt.ExecContext(ctx, journalID, time.Now().UTC(), fmt.Sprintf("Stock split %s x%0.6f", symbol, multiplier)); err != nil { return uuid.Nil, err }

        // Debit/Credit Inventory to reflect quantity change (quantity field)
        invAccount := fmt.Sprintf("Inventory:Stocks:%s", symbol)
        if deltaQty >= 0 {
            // Debit inventory for increase
            if _, err = pStmt.ExecContext(ctx, uuid.New(), journalID, invAccount, (*float64)(nil), &deltaQty, &symbol); err != nil { return uuid.Nil, err }
        } else {
            dq := -deltaQty
            // Credit inventory for decrease (use negative quantity)
            neg := -dq
            if _, err = pStmt.ExecContext(ctx, uuid.New(), journalID, invAccount, (*float64)(nil), &neg, &symbol); err != nil { return uuid.Nil, err }
        }

        // Update holding
        if _, err = tx.ExecContext(ctx, `UPDATE holdings SET quantity=$1 WHERE user_id=$2 AND symbol=$3`, newQty, userID, symbol); err != nil { return uuid.Nil, err }
    }
    if err := rows.Err(); err != nil { return uuid.Nil, err }

    if err = tx.Commit(); err != nil { return uuid.Nil, err }
    logrus.WithFields(logrus.Fields{"action_id": actionID, "symbol": symbol, "multiplier": multiplier}).Info("applied stock split")
    return actionID, nil
}

// AdjustHistoricalRewards updates reward_events quantities by multiplier for dates before effectiveDate.
func (s *CorporateService) AdjustHistoricalRewards(ctx context.Context, symbol string, multiplier float64, effectiveDate time.Time) error {
    _, err := s.db.ExecContext(ctx, `UPDATE reward_events SET quantity = quantity / $1 WHERE symbol=$2 AND rewarded_at < $3`, multiplier, symbol, effectiveDate)
    if err != nil {
        logrus.WithError(err).WithField("symbol", symbol).Error("failed to adjust historical rewards")
    }
    return err
}


