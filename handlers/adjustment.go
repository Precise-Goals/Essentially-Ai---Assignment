package handlers

import (
    "database/sql"
    "net/http"
    "time"

    "github.com/gin-gonic/gin"
    "github.com/google/uuid"
    "github.com/sirupsen/logrus"
)

type AdjustmentHandler struct {
    DB *sql.DB
}

type adjustmentRequest struct {
    ExternalOrID string `json:"external_id_or_reward_id"`
    Reason       string `json:"reason"`
}

func (h *AdjustmentHandler) Register(r *gin.Engine) {
    r.POST("/reward/adjustment", h.postAdjustment)
}

func (h *AdjustmentHandler) postAdjustment(c *gin.Context) {
    var req adjustmentRequest
    if err := c.ShouldBindJSON(&req); err != nil || req.ExternalOrID == "" {
        c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
        return
    }

    // Locate the reward_event by external_id or id
    var rewardID uuid.UUID
    var journalID uuid.UUID
    var userID uuid.UUID
    var symbol string
    var qty float64
    var reversed bool

    // Try by external_id first
    err := h.DB.QueryRowContext(c, `SELECT id, journal_id, user_id, symbol, quantity, reversed FROM reward_events WHERE external_id=$1`, req.ExternalOrID).Scan(&rewardID, &journalID, &userID, &symbol, &qty, &reversed)
    if err == sql.ErrNoRows {
        // Try parse as UUID and lookup by id
        if id, parseErr := uuid.Parse(req.ExternalOrID); parseErr == nil {
            err = h.DB.QueryRowContext(c, `SELECT id, journal_id, user_id, symbol, quantity, reversed FROM reward_events WHERE id=$1`, id).Scan(&rewardID, &journalID, &userID, &symbol, &qty, &reversed)
        }
    }
    if err != nil {
        if err == sql.ErrNoRows {
            c.JSON(http.StatusNotFound, gin.H{"error": "reward not found"})
            return
        }
        logrus.WithError(err).Error("lookup reward failed")
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
        return
    }
    if reversed {
        c.JSON(http.StatusBadRequest, gin.H{"error": "reward already reversed"})
        return
    }

    tx, err := h.DB.BeginTx(c, nil)
    if err != nil {
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
        return
    }
    defer func() {
        if err != nil {
            _ = tx.Rollback()
        }
    }()

    // Mark reward as reversed
    if _, err = tx.ExecContext(c, `UPDATE reward_events SET reversed=true WHERE id=$1`, rewardID); err != nil {
        logrus.WithError(err).Error("failed to mark reward reversed")
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
        return
    }

    // Create reversal journal
    reversalJournalID := uuid.New()
    if _, err = tx.ExecContext(c, `INSERT INTO journal_entries (id, created_at, description) VALUES ($1,$2,$3)`, reversalJournalID, time.Now().UTC(), "Reversal of reward "+rewardID.String()); err != nil {
        logrus.WithError(err).Error("failed to create reversal journal")
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
        return
    }

    // Mirror postings with negative amounts/quantities from the original journal
    rows, err := tx.QueryContext(c, `SELECT account, amount_in_inr, quantity, symbol FROM ledger_postings WHERE journal_id=$1`, journalID)
    if err != nil {
        logrus.WithError(err).Error("failed to load original postings")
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
        return
    }
    defer rows.Close()

    pStmt, err := tx.PrepareContext(c, `INSERT INTO ledger_postings (id, journal_id, account, amount_in_inr, quantity, symbol) VALUES ($1,$2,$3,$4,$5,$6)`)
    if err != nil {
        logrus.WithError(err).Error("prepare reversal posting failed")
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
        return
    }
    defer pStmt.Close()

    for rows.Next() {
        var account string
        var amountPtr *float64
        var qtyPtr *float64
        var symPtr *string
        if err := rows.Scan(&account, &amountPtr, &qtyPtr, &symPtr); err != nil {
            logrus.WithError(err).Error("scan original posting failed")
            c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
            return
        }
        // Negate values if present
        var negAmount *float64
        var negQty *float64
        if amountPtr != nil {
            v := -(*amountPtr)
            negAmount = &v
        }
        if qtyPtr != nil {
            v := -(*qtyPtr)
            negQty = &v
        }
        if _, err = pStmt.ExecContext(c, uuid.New(), reversalJournalID, account, negAmount, negQty, symPtr); err != nil {
            logrus.WithError(err).Error("insert reversal posting failed")
            c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
            return
        }
    }
    if err := rows.Err(); err != nil {
        logrus.WithError(err).Error("iterate original postings failed")
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
        return
    }

    // Update holdings: subtract quantity
    if _, err = tx.ExecContext(c, `UPDATE holdings SET quantity = quantity - $1 WHERE user_id=$2 AND symbol=$3`, qty, userID, symbol); err != nil {
        logrus.WithError(err).Error("update holdings failed")
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
        return
    }

    if err = tx.Commit(); err != nil {
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
        return
    }

    c.JSON(http.StatusOK, gin.H{"reversal_journal_id": reversalJournalID})
}


