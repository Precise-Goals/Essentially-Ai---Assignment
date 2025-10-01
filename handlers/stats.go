package handlers

import (
    "database/sql"
    "fmt"
    "net/http"
    "strings"
    "time"
    "os"
    "strconv"

    "github.com/gin-gonic/gin"
    "github.com/google/uuid"
    "github.com/sirupsen/logrus"
)

type StatsHandler struct {
    DB *sql.DB
}

func (h *StatsHandler) Register(r *gin.Engine) {
    r.GET("/stats/:userId", h.getStats)
    r.GET("/portfolio/:userId", h.getPortfolio)
}

func (h *StatsHandler) getStats(c *gin.Context) {
    userIdStr := c.Param("userId")
    userID, err := uuid.Parse(userIdStr)
    if err != nil {
        c.JSON(http.StatusBadRequest, gin.H{"error": "invalid userId"})
        return
    }

    // Total shares today per symbol
    start := time.Now().UTC().Truncate(24 * time.Hour)
    end := start.Add(24 * time.Hour)

    totals := map[string]float64{}
    rows, err := h.DB.QueryContext(c, `SELECT symbol, COALESCE(SUM(quantity),0) AS qty
        FROM reward_events
        WHERE user_id=$1 AND reversed=false AND rewarded_at >= $2 AND rewarded_at < $3
        GROUP BY symbol`, userID, start, end)
    if err != nil {
        logrus.WithError(err).Error("query totals today failed")
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
        return
    }
    for rows.Next() {
        var symbol string
        var qty float64
        if err := rows.Scan(&symbol, &qty); err != nil {
            _ = rows.Close()
            logrus.WithError(err).Error("scan totals today failed")
            c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
            return
        }
        totals[symbol] = qty
    }
    if err := rows.Close(); err != nil {
        logrus.WithError(err).Warn("closing rows failed")
    }

    // Current portfolio value = sum(holding.qty * latest price)
    // Fetch holdings
    hRows, err := h.DB.QueryContext(c, `SELECT symbol, quantity FROM holdings WHERE user_id=$1`, userID)
    if err != nil {
        logrus.WithError(err).Error("query holdings failed")
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
        return
    }
    var symbols []string
    qtyBySymbol := map[string]float64{}
    for hRows.Next() {
        var sym string
        var qty float64
        if err := hRows.Scan(&sym, &qty); err != nil {
            _ = hRows.Close()
            logrus.WithError(err).Error("scan holding failed")
            c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
            return
        }
        qtyBySymbol[sym] = qty
        symbols = append(symbols, sym)
    }
    _ = hRows.Close()

    portfolioValue := 0.0
    anyPriceStale := false
    if len(symbols) > 0 {
        placeholders := make([]string, len(symbols))
        args := make([]interface{}, len(symbols))
        for i, s := range symbols {
            placeholders[i] = fmt.Sprintf("$%d", i+1)
            args[i] = s
        }
        q := fmt.Sprintf("SELECT symbol, price_inr, fetched_at FROM prices WHERE symbol IN (%s)", strings.Join(placeholders, ","))
        pRows, err := h.DB.QueryContext(c, q, args...)
        if err != nil {
            logrus.WithError(err).Error("query prices failed")
            c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
            return
        }
        priceBySymbol := map[string]float64{}
        tsBySymbol := map[string]time.Time{}
        for pRows.Next() {
            var sym string
            var price float64
            var f time.Time
            if err := pRows.Scan(&sym, &price, &f); err != nil {
                _ = pRows.Close()
                logrus.WithError(err).Error("scan price failed")
                c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
                return
            }
            priceBySymbol[sym] = price
            tsBySymbol[sym] = f
        }
        _ = pRows.Close()
        // Check staleness
        staleMinutes := 15
        if env := os.Getenv("PRICE_STALE_MINUTES"); env != "" {
            if n, err := strconv.Atoi(env); err == nil && n > 0 { staleMinutes = n }
        }
        staleDur := time.Duration(staleMinutes) * time.Minute
        for sym, qty := range qtyBySymbol {
            price := priceBySymbol[sym]
            ts := tsBySymbol[sym]
            if !ts.IsZero() && time.Since(ts) > staleDur { anyPriceStale = true }
            portfolioValue += qty * price
        }
    }

    c.JSON(http.StatusOK, gin.H{
        "total_shares_today":      totals,
        "portfolio_value_inr":     round2(portfolioValue),
        "price_stale":             anyPriceStale,
    })
}

func (h *StatsHandler) getPortfolio(c *gin.Context) {
    userIdStr := c.Param("userId")
    userID, err := uuid.Parse(userIdStr)
    if err != nil {
        c.JSON(http.StatusBadRequest, gin.H{"error": "invalid userId"})
        return
    }

    // Fetch holdings
    rows, err := h.DB.QueryContext(c, `SELECT symbol, quantity FROM holdings WHERE user_id=$1`, userID)
    if err != nil {
        logrus.WithError(err).Error("query holdings failed")
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
        return
    }
    var symbols []string
    qtyBySymbol := map[string]float64{}
    for rows.Next() {
        var sym string
        var qty float64
        if err := rows.Scan(&sym, &qty); err != nil {
            _ = rows.Close()
            logrus.WithError(err).Error("scan holding failed")
            c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
            return
        }
        qtyBySymbol[sym] = qty
        symbols = append(symbols, sym)
    }
    _ = rows.Close()

    // Fetch latest prices
    type item struct{
        Symbol string  `json:"symbol"`
        Quantity float64 `json:"quantity"`
        LatestPrice float64 `json:"latest_price_inr"`
        Value float64 `json:"value_inr"`
        PriceStale bool `json:"price_stale"`
    }

    var out []item
    if len(symbols) > 0 {
        placeholders := make([]string, len(symbols))
        args := make([]interface{}, len(symbols))
        for i, s := range symbols {
            placeholders[i] = fmt.Sprintf("$%d", i+1)
            args[i] = s
        }
        q := fmt.Sprintf("SELECT symbol, price_inr, fetched_at FROM prices WHERE symbol IN (%s)", strings.Join(placeholders, ","))
        pRows, err := h.DB.QueryContext(c, q, args...)
        if err != nil {
            logrus.WithError(err).Error("query prices failed")
            c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
            return
        }
        priceBySymbol := map[string]float64{}
        tsBySymbol := map[string]time.Time{}
        for pRows.Next() {
            var sym string
            var price float64
            var f time.Time
            if err := pRows.Scan(&sym, &price, &f); err != nil {
                _ = pRows.Close()
                logrus.WithError(err).Error("scan price failed")
                c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
                return
            }
            priceBySymbol[sym] = price
            tsBySymbol[sym] = f
        }
        _ = pRows.Close()

        // Staleness window from env
        staleMinutes := 15
        if env := os.Getenv("PRICE_STALE_MINUTES"); env != "" {
            if n, err := strconv.Atoi(env); err == nil && n > 0 { staleMinutes = n }
        }
        staleDur := time.Duration(staleMinutes) * time.Minute
        for _, sym := range symbols {
            price := priceBySymbol[sym]
            qty := qtyBySymbol[sym]
            ts := tsBySymbol[sym]
            stale := time.Since(ts) > staleDur
            out = append(out, item{Symbol: sym, Quantity: qty, LatestPrice: round2(price), Value: round2(qty * price), PriceStale: stale})
        }
    }

    c.JSON(http.StatusOK, out)
}

func round2(v float64) float64 {
    const p = 100.0
    if v >= 0 { return float64(int64(v*p+0.5))/p }
    return float64(int64(v*p-0.5))/p
}


