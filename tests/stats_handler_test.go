package tests

import (
    "database/sql"
    "net/http"
    "net/http/httptest"
    "testing"

    sqlmock "github.com/DATA-DOG/go-sqlmock"
    "github.com/gin-gonic/gin"
    "github.com/google/uuid"

    "stocky-assignment/handlers"
)

func TestGetPortfolio(t *testing.T) {
    db, mock, err := sqlmock.New()
    if err != nil { t.Fatalf("error: %v", err) }
    defer db.Close()

    r := gin.Default()
    h := &handlers.StatsHandler{DB: db}
    h.Register(r)

    userID := uuid.New()

    mock.ExpectQuery("SELECT symbol, quantity FROM holdings").WithArgs(userID).WillReturnRows(sqlmock.NewRows([]string{"symbol","quantity"}).AddRow("AAPL", 2.0))
    mock.ExpectQuery("SELECT symbol, price_inr, fetched_at FROM prices").WillReturnRows(sqlmock.NewRows([]string{"symbol","price_inr","fetched_at"}).AddRow("AAPL", 100.0, "2024-10-01T00:00:00Z"))

    req := httptest.NewRequest(http.MethodGet, "/portfolio/"+userID.String(), nil)
    w := httptest.NewRecorder()
    r.ServeHTTP(w, req)

    if w.Code != http.StatusOK {
        t.Fatalf("expected 200, got %d (%s)", w.Code, w.Body.String())
    }
}
