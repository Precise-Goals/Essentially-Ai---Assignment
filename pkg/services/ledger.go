package services

import (
    "context"
    "database/sql"
    "fmt"
    "time"

    "github.com/google/uuid"
    "github.com/sirupsen/logrus"

    "stocky-assignment/pkg/models"
)

type LedgerService struct {
    db *sql.DB
}

func NewLedgerService(db *sql.DB) *LedgerService {
    return &LedgerService{db: db}
}

// CreateJournal creates a journal entry with the provided postings.
func (s *LedgerService) CreateJournal(ctx context.Context, description string, postings []models.LedgerPosting) (uuid.UUID, error) {
    tx, err := s.db.BeginTx(ctx, nil)
    if err != nil {
        return uuid.Nil, err
    }
    defer func() {
        if err != nil {
            _ = tx.Rollback()
        }
    }()

    journalID := uuid.New()
    jStmt, err := tx.PrepareContext(ctx, `INSERT INTO journal_entries (id, created_at, description) VALUES ($1,$2,$3)`) 
    if err != nil { return uuid.Nil, err }
    defer jStmt.Close()
    if _, err = jStmt.ExecContext(ctx, journalID, time.Now().UTC(), description); err != nil {
        return uuid.Nil, err
    }

    pStmt, err := tx.PrepareContext(ctx, `INSERT INTO ledger_postings (id, journal_id, account, amount_in_inr, quantity, symbol) VALUES ($1,$2,$3,$4,$5,$6)`) 
    if err != nil { return uuid.Nil, err }
    defer pStmt.Close()
    for _, p := range postings {
        pid := uuid.New()
        if _, err = pStmt.ExecContext(ctx, pid, journalID, p.Account, p.AmountInINR, p.Quantity, p.Symbol); err != nil {
            return uuid.Nil, err
        }
    }

    if err = tx.Commit(); err != nil {
        return uuid.Nil, err
    }

    logrus.WithField("journal_id", journalID).Info("journal created with postings")
    return journalID, nil
}

// CreateRewardJournal creates a journal and updates holdings for a reward event.
// Fees are expressed as a map of account => amount (positive means credit).
func (s *LedgerService) CreateRewardJournal(ctx context.Context, userID uuid.UUID, symbol string, quantity float64, costInINR float64, fees map[string]float64) (uuid.UUID, error) {
    tx, err := s.db.BeginTx(ctx, nil)
    if err != nil {
        return uuid.Nil, err
    }
    defer func() {
        if err != nil {
            _ = tx.Rollback()
        }
    }()

    journalID := uuid.New()
    // Journal entry
    if _, err = tx.ExecContext(ctx, `INSERT INTO journal_entries (id, created_at, description) VALUES ($1,$2,$3)`, journalID, time.Now().UTC(), fmt.Sprintf("Reward acquisition %s", symbol)); err != nil {
        return uuid.Nil, err
    }

    // Postings
    pStmt, err := tx.PrepareContext(ctx, `INSERT INTO ledger_postings (id, journal_id, account, amount_in_inr, quantity, symbol) VALUES ($1,$2,$3,$4,$5,$6)`) 
    if err != nil { return uuid.Nil, err }
    defer pStmt.Close()

    // 1) Debit Inventory:Stocks:<SYMBOL> -> quantity as quantity field
    invAccount := fmt.Sprintf("Inventory:Stocks:%s", symbol)
    if _, err = pStmt.ExecContext(ctx, uuid.New(), journalID, invAccount, (*float64)(nil), &quantity, &symbol); err != nil {
        return uuid.Nil, err
    }

    // 2) Credit Cash:INR -> -cost_in_inr (amount_in_inr)
    cash := -costInINR
    cashAccount := "Cash:INR"
    if _, err = pStmt.ExecContext(ctx, uuid.New(), journalID, cashAccount, &cash, (*float64)(nil), (*string)(nil)); err != nil {
        return uuid.Nil, err
    }

    // 3) Fees postings if exist: credit fee accounts
    for account, amt := range fees {
        a := amt // copy for address
        if _, err = pStmt.ExecContext(ctx, uuid.New(), journalID, account, &a, (*float64)(nil), (*string)(nil)); err != nil {
            return uuid.Nil, err
        }
    }

    // Update holdings: upsert
    // Try update; if 0 rows affected, insert
    res, err := tx.ExecContext(ctx, `UPDATE holdings SET quantity = quantity + $1 WHERE user_id = $2 AND symbol = $3`, quantity, userID, symbol)
    if err != nil { return uuid.Nil, err }
    rows, err := res.RowsAffected()
    if err != nil { return uuid.Nil, err }
    if rows == 0 {
        if _, err = tx.ExecContext(ctx, `INSERT INTO holdings (user_id, symbol, quantity) VALUES ($1,$2,$3)`, userID, symbol, quantity); err != nil {
            return uuid.Nil, err
        }
    }

    if err = tx.Commit(); err != nil {
        return uuid.Nil, err
    }

    logrus.WithFields(logrus.Fields{"journal_id": journalID, "user_id": userID, "symbol": symbol, "quantity": quantity}).Info("reward journal created and holdings updated")
    return journalID, nil
}


