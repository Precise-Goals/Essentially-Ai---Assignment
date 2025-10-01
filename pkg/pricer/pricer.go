package pricer

import (
    "context"
    "database/sql"
    "errors"
    "fmt"
    "math/rand"
    "strings"
    "time"

    "github.com/sirupsen/logrus"
)

// Service periodically writes random prices for configured symbols and serves read APIs.
type Service struct {
    db       *sql.DB
    symbols  []string
    interval time.Duration
    rng      *rand.Rand
    warnedRandom bool
}

// New constructs a pricing service. Use Start to begin background updates.
func New(db *sql.DB, symbols []string) *Service {
    return &Service{
        db:       db,
        symbols:  symbols,
        interval: time.Hour,
        rng:      rand.New(rand.NewSource(time.Now().UnixNano())),
    }
}

// Start launches the background ticker to upsert prices hourly until ctx cancellation.
func (s *Service) Start(ctx context.Context) {
    // Run once immediately
    s.refreshOnce(context.Background())

    ticker := time.NewTicker(s.interval)
    go func() {
        defer ticker.Stop()
        for {
            select {
            case <-ctx.Done():
                return
            case <-ticker.C:
                s.refreshOnce(context.Background())
            }
        }
    }()
}

func (s *Service) refreshOnce(ctx context.Context) {
    if len(s.symbols) == 0 {
        return
    }
    // Generate and upsert a pseudo-random price per symbol
    if !s.warnedRandom {
        logrus.Warn("price API unavailable; falling back to random price generator")
        s.warnedRandom = true
    }
    for _, symbol := range s.symbols {
        // Price range ~ [50, 500) with 2 decimals, but store with 4
        base := 50.0 + s.rng.Float64()*450.0
        // Small random walk noise
        noise := (s.rng.Float64() - 0.5) * 2.0
        price := base + noise
        if price < 1 {
            price = 1
        }
        fetchedAt := time.Now().UTC()
        _, err := s.db.ExecContext(ctx, `INSERT INTO prices (symbol, price_inr, fetched_at) VALUES ($1,$2,$3)
            ON CONFLICT (symbol) DO UPDATE SET price_inr = EXCLUDED.price_inr, fetched_at = EXCLUDED.fetched_at`, symbol, price, fetchedAt)
        if err != nil {
            logrus.WithError(err).WithField("symbol", symbol).Warn("failed to upsert random price")
        }
    }
}

// GetLatestPrice returns the latest price_inr for the given symbol using the service DB.
func (s *Service) GetLatestPrice(ctx context.Context, symbol string) (float64, time.Time, error) {
    row := s.db.QueryRowContext(ctx, `SELECT price_inr, fetched_at FROM prices WHERE symbol = $1 ORDER BY fetched_at DESC LIMIT 1`, symbol)
    var price float64
    var fetchedAt time.Time
    if err := row.Scan(&price, &fetchedAt); err != nil {
        return 0, time.Time{}, err
    }
    return price, fetchedAt, nil
}

// GetBatchLatest returns latest prices for a batch of symbols.
func (s *Service) GetBatchLatest(ctx context.Context, symbols []string) (map[string]float64, map[string]time.Time, error) {
    if len(symbols) == 0 {
        return map[string]float64{}, map[string]time.Time{}, nil
    }
    placeholders := make([]string, len(symbols))
    args := make([]interface{}, len(symbols))
    for i, sym := range symbols {
        placeholders[i] = fmt.Sprintf("$%d", i+1)
        args[i] = sym
    }
    query := fmt.Sprintf("SELECT symbol, price_inr, fetched_at FROM prices WHERE symbol IN (%s)", strings.Join(placeholders, ","))
    rows, err := s.db.QueryContext(ctx, query, args...)
    if err != nil {
        return nil, nil, err
    }
    defer rows.Close()
    out := make(map[string]float64, len(symbols))
    ts := make(map[string]time.Time, len(symbols))
    for rows.Next() {
        var sym string
        var price float64
        var f time.Time
        if err := rows.Scan(&sym, &price, &f); err != nil {
            return nil, nil, err
        }
        out[sym] = price
        ts[sym] = f
    }
    if len(out) == 0 {
        return nil, nil, errors.New("no prices available")
    }
    return out, ts, rows.Err()
}

// ---- Backward-compatibility helpers (function-style) ----

var defaultSvc *Service

// Init configures a default service for package-level helpers.
func Init(db *sql.DB, symbols []string) *Service {
    defaultSvc = New(db, symbols)
    return defaultSvc
}

// StartBackground starts the default service ticker if initialized.
func StartBackground(ctx context.Context) {
    if defaultSvc != nil {
        defaultSvc.Start(ctx)
    }
}

// GetLatestPrice queries price with an explicit DB (legacy helper used elsewhere).
func GetLatestPrice(ctx context.Context, db *sql.DB, symbol string) (float64, error) {
    row := db.QueryRowContext(ctx, `SELECT price_inr FROM prices WHERE symbol = $1 ORDER BY fetched_at DESC LIMIT 1`, symbol)
    var price float64
    if err := row.Scan(&price); err != nil {
        return 0, err
    }
    return price, nil
}



