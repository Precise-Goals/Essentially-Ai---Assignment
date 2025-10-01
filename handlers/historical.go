package handlers

import (
    "database/sql"
    "net/http"
    "time"

    "github.com/gin-gonic/gin"
    "github.com/google/uuid"
    "github.com/sirupsen/logrus"
)

type HistoricalHandler struct {
    DB *sql.DB
}

type historicalPoint struct {
    Date     string  `json:"date"`
    INRValue float64 `json:"inr_value"`
}

func (h *HistoricalHandler) Register(r *gin.Engine) {
    r.GET("/historical-inr/:userId", h.getHistoricalINR)
}

func (h *HistoricalHandler) getHistoricalINR(c *gin.Context) {
    userIdStr := c.Param("userId")
    userID, err := uuid.Parse(userIdStr)
    if err != nil {
        c.JSON(http.StatusBadRequest, gin.H{"error": "invalid userId"})
        return
    }

    // Determine date range: from first reward date to yesterday (UTC)
    var minDate time.Time
    if err := h.DB.QueryRowContext(c, `SELECT DATE(MIN(rewarded_at)) FROM reward_events WHERE user_id=$1 AND reversed=false`, userID).Scan(&minDate); err != nil && err != sql.ErrNoRows {
        logrus.WithError(err).Error("failed to get min reward date")
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
        return
    }
    todayUTC := time.Now().UTC().Truncate(24 * time.Hour)
    endDate := todayUTC.AddDate(0, 0, -1) // yesterday

    if minDate.IsZero() || minDate.After(endDate) {
        c.JSON(http.StatusOK, []historicalPoint{})
        return
    }

    // Pre-fetch distinct symbols for the user
    symRows, err := h.DB.QueryContext(c, `SELECT DISTINCT symbol FROM reward_events WHERE user_id=$1 AND reversed=false`, userID)
    if err != nil {
        logrus.WithError(err).Error("failed to get symbols")
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
        return
    }
    var symbols []string
    for symRows.Next() {
        var s string
        if err := symRows.Scan(&s); err != nil {
            _ = symRows.Close()
            logrus.WithError(err).Error("failed scanning symbol")
            c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
            return
        }
        symbols = append(symbols, s)
    }
    symRows.Close()

    // Prepare statements
    qtyStmt, err := h.DB.PrepareContext(c, `SELECT COALESCE(SUM(quantity),0) FROM reward_events WHERE user_id=$1 AND symbol=$2 AND reversed=false AND rewarded_at < $3`)
    if err != nil {
        logrus.WithError(err).Error("prepare qty stmt failed")
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
        return
    }
    defer qtyStmt.Close()

    priceDayStmt, err := h.DB.PrepareContext(c, `SELECT price_inr FROM prices WHERE symbol=$1 AND fetched_at >= $2 AND fetched_at < $3 ORDER BY fetched_at DESC LIMIT 1`)
    if err != nil {
        logrus.WithError(err).Error("prepare price day stmt failed")
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
        return
    }
    defer priceDayStmt.Close()

    priceBeforeStmt, err := h.DB.PrepareContext(c, `SELECT price_inr FROM prices WHERE symbol=$1 AND fetched_at < $2 ORDER BY fetched_at DESC LIMIT 1`)
    if err != nil {
        logrus.WithError(err).Error("prepare price before stmt failed")
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
        return
    }
    defer priceBeforeStmt.Close()

    var points []historicalPoint
    for day := minDate.Truncate(24 * time.Hour); !day.After(endDate); day = day.AddDate(0, 0, 1) {
        dayStart := day
        dayEnd := day.AddDate(0, 0, 1)
        total := 0.0
        for _, sym := range symbols {
            // Holdings quantity up to end of this day
            var qty float64
            if err := qtyStmt.QueryRowContext(c, userID, sym, dayEnd).Scan(&qty); err != nil {
                logrus.WithError(err).WithField("symbol", sym).Warn("quantity query failed")
                continue
            }
            if qty == 0 {
                continue
            }
            // Price snapshot for the day
            var price float64
            err = priceDayStmt.QueryRowContext(c, sym, dayStart, dayEnd).Scan(&price)
            if err == sql.ErrNoRows {
                // Fallback: latest price before end of day
                if err2 := priceBeforeStmt.QueryRowContext(c, sym, dayEnd).Scan(&price); err2 != nil {
                    logrus.WithError(err2).WithField("symbol", sym).Warn("no price for day or before; skipping")
                    continue
                }
            } else if err != nil {
                logrus.WithError(err).WithField("symbol", sym).Warn("price query failed")
                continue
            }
            total += qty * price
        }
        points = append(points, historicalPoint{Date: dayStart.Format("2006-01-02"), INRValue: round2(total)})
    }

    c.JSON(http.StatusOK, points)
}

func round2(v float64) float64 {
    const p = 100.0
    if v >= 0 { return float64(int64(v*p+0.5)) / p }
    return float64(int64(v*p-0.5)) / p
}


