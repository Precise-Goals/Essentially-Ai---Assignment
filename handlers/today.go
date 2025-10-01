package handlers

import (
    "database/sql"
    "net/http"
    "time"

    "github.com/gin-gonic/gin"
    "github.com/google/uuid"
    "github.com/sirupsen/logrus"
)

type TodayHandler struct {
    DB *sql.DB
}

type todayEvent struct {
    ID         uuid.UUID `json:"id"`
    Symbol     string    `json:"symbol"`
    Quantity   float64   `json:"quantity"`
    CostInINR  float64   `json:"cost_in_inr"`
    RewardedAt time.Time `json:"rewarded_at"`
    Reason     string    `json:"reason"`
}

func (h *TodayHandler) Register(r *gin.Engine) {
    r.GET("/today-stocks/:userId", h.getTodayStocks)
}

func (h *TodayHandler) getTodayStocks(c *gin.Context) {
    userIdStr := c.Param("userId")
    userID, err := uuid.Parse(userIdStr)
    if err != nil {
        c.JSON(http.StatusBadRequest, gin.H{"error": "invalid userId"})
        return
    }

    start := time.Now().UTC().Truncate(24 * time.Hour)
    end := start.Add(24 * time.Hour)

    stmt, err := h.DB.PrepareContext(c, `SELECT id, symbol, quantity, cost_in_inr, rewarded_at, reason FROM reward_events WHERE user_id=$1 AND reversed=false AND rewarded_at >= $2 AND rewarded_at < $3 ORDER BY rewarded_at ASC`)
    if err != nil {
        logrus.WithError(err).Error("prepare today rewards query failed")
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
        return
    }
    defer stmt.Close()

    rows, err := stmt.QueryContext(c, userID, start, end)
    if err != nil {
        logrus.WithError(err).Error("query today rewards failed")
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
        return
    }
    defer rows.Close()

    var out []todayEvent
    for rows.Next() {
        var e todayEvent
        if err := rows.Scan(&e.ID, &e.Symbol, &e.Quantity, &e.CostInINR, &e.RewardedAt, &e.Reason); err != nil {
            logrus.WithError(err).Error("scan today reward row failed")
            c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
            return
        }
        e.CostInINR = round2(e.CostInINR)
        out = append(out, e)
    }
    if err := rows.Err(); err != nil {
        logrus.WithError(err).Error("iterate today rewards failed")
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
        return
    }

    c.JSON(http.StatusOK, out)
}

func round2(v float64) float64 {
    const p = 100.0
    if v >= 0 { return float64(int64(v*p+0.5))/p }
    return float64(int64(v*p-0.5))/p
}


