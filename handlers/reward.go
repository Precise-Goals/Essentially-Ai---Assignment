package handlers

import (
    "database/sql"
    "net/http"
    "time"

    "github.com/gin-gonic/gin"
    "github.com/google/uuid"
    "github.com/sirupsen/logrus"
    "github.com/lib/pq"

    "stocky-assignment/pkg/pricer"
    "stocky-assignment/pkg/services"
)

type RewardHandler struct {
    DB      *sql.DB
    Ledger  *services.LedgerService
}

type rewardRequest struct {
    UserID     string  `json:"user_id"`
    Symbol     string  `json:"symbol"`
    Quantity   float64 `json:"quantity"`
    ExternalID string  `json:"external_id"`
    Timestamp  int64   `json:"timestamp"`
    Reason     string  `json:"reason"`
}

func (h *RewardHandler) Register(r *gin.Engine) {
    r.POST("/reward", h.postReward)
}

func (h *RewardHandler) postReward(c *gin.Context) {
    var req rewardRequest
    if err := c.ShouldBindJSON(&req); err != nil {
        c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON"})
        return
    }
    if req.Symbol == "" || req.Quantity <= 0 || req.UserID == "" {
        c.JSON(http.StatusBadRequest, gin.H{"error": "missing or invalid fields"})
        return
    }

    userID, err := uuid.Parse(req.UserID)
    if err != nil {
        c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user_id"})
        return
    }

    // Validate user exists
    var tmp string
    if err := h.DB.QueryRowContext(c, `SELECT id FROM users WHERE id=$1`, userID).Scan(&tmp); err != nil {
        if err == sql.ErrNoRows {
            c.JSON(http.StatusBadRequest, gin.H{"error": "user not found"})
            return
        }
        logrus.WithError(err).Error("user lookup failed")
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
        return
    }

    // Resolve idempotency key: prefer body external_id, fallback to Idempotency-Key header
    idempKey := req.ExternalID
    if idempKey == "" {
        idempKey = c.GetHeader("Idempotency-Key")
    }
    if idempKey == "" {
        c.JSON(http.StatusBadRequest, gin.H{"error": "external_id or Idempotency-Key required"})
        return
    }

    // Idempotency: check existing reward by key
    var existingRewardID uuid.UUID
    var existingJournalID uuid.UUID
    var existingCost float64
    err = h.DB.QueryRowContext(c, `SELECT id, journal_id, cost_in_inr FROM reward_events WHERE external_id=$1`, idempKey).Scan(&existingRewardID, &existingJournalID, &existingCost)
    if err == nil {
        logrus.WithFields(logrus.Fields{"external_id": idempKey, "reward_id": existingRewardID}).Warn("idempotent replay detected (pre-insert)")
        c.JSON(http.StatusOK, gin.H{"reward_id": existingRewardID, "journal_id": existingJournalID, "cost_in_inr": existingCost})
        return
    } else if err != sql.ErrNoRows {
        logrus.WithError(err).Error("idempotency check failed")
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
        return
    }

    // Get latest price
    price, err := pricer.GetLatestPrice(c, h.DB, req.Symbol)
    if err != nil {
        logrus.WithError(err).Error("price fetch failed")
        c.JSON(http.StatusBadRequest, gin.H{"error": "price unavailable"})
        return
    }
    costInINR := price * req.Quantity

    // Simulate fees
    fees := map[string]float64{
        "Fees:Brokerage":   0.005 * costInINR, // 0.5%
        "Fees:STT":         0.001 * costInINR, // 0.1%
    }

    // Create ledger journal
    journalID, err := h.Ledger.CreateRewardJournal(c, userID, req.Symbol, req.Quantity, costInINR, fees)
    if err != nil {
        logrus.WithError(err).Error("ledger journal creation failed")
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
        return
    }

    // Insert reward_event
    rewardedAt := time.Unix(req.Timestamp, 0).UTC()
    rewardID := uuid.New()
    _, err = h.DB.ExecContext(c, `INSERT INTO reward_events (id, user_id, symbol, quantity, external_id, reason, cost_in_inr, journal_id, rewarded_at, reversed) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
        rewardID, userID, req.Symbol, req.Quantity, idempKey, req.Reason, costInINR, journalID, rewardedAt, false)
    if err != nil {
        // Handle unique violation on external_id for idempotency
        var pqErr *pq.Error
        if errors.As(err, &pqErr) && pqErr.Code == "23505" {
            // Fetch existing and return 200
            err2 := h.DB.QueryRowContext(c, `SELECT id, journal_id, cost_in_inr FROM reward_events WHERE external_id=$1`, idempKey).Scan(&existingRewardID, &existingJournalID, &existingCost)
            if err2 == nil {
                logrus.WithFields(logrus.Fields{"external_id": idempKey, "reward_id": existingRewardID}).Warn("idempotent replay detected (on-insert)")
                c.JSON(http.StatusOK, gin.H{"reward_id": existingRewardID, "journal_id": existingJournalID, "cost_in_inr": existingCost})
                return
            }
        }
        logrus.WithError(err).Error("insert reward_event failed")
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
        return
    }

    c.JSON(http.StatusCreated, gin.H{
        "reward_id":   rewardID,
        "journal_id":  journalID,
        "cost_in_inr": round2(costInINR),
    })
}

func round2(v float64) float64 {
    const p = 100.0
    if v >= 0 { return float64(int64(v*p+0.5))/p }
    return float64(int64(v*p-0.5))/p
}


