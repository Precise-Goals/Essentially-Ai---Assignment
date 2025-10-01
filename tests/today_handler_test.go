package tests

import (
    "net/http"
    "net/http/httptest"
    "testing"
    "time"

    sqlmock "github.com/DATA-DOG/go-sqlmock"
    "github.com/gin-gonic/gin"
    "github.com/google/uuid"

    "stocky-assignment/handlers"
)

func TestGetTodayStocks(t *testing.T) {
    db, mock, err := sqlmock.New()
    if err != nil { t.Fatalf("error: %v", err) }
    defer db.Close()

    r := gin.Default()
    h := &handlers.TodayHandler{DB: db}
    h.Register(r)

    userID := uuid.New()
    start := time.Now().UTC().Truncate(24 * time.Hour)
    end := start.Add(24 * time.Hour)

    mock.ExpectPrepare("SELECT id, symbol, quantity, cost_in_inr, rewarded_at, reason FROM reward_events").
        ExpectQuery().
        WithArgs(userID, start, end).
        WillReturnRows(sqlmock.NewRows([]string{"id","symbol","quantity","cost_in_inr","rewarded_at","reason"}).
            AddRow(uuid.New(), "AAPL", 1.0, 100.1234, start.Add(time.Hour), "bonus"))

    req := httptest.NewRequest(http.MethodGet, "/today-stocks/"+userID.String(), nil)
    w := httptest.NewRecorder()
    r.ServeHTTP(w, req)
    if w.Code != http.StatusOK {
        t.Fatalf("expected 200, got %d (%s)", w.Code, w.Body.String())
    }
}


