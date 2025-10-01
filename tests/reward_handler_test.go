package tests

import (
    "bytes"
    "encoding/json"
    "net/http"
    "net/http/httptest"
    "testing"
    "time"

    sqlmock "github.com/DATA-DOG/go-sqlmock"
    "github.com/gin-gonic/gin"
    "github.com/google/uuid"

    "stocky-assignment/handlers"
    "stocky-assignment/pkg/services"
)

func TestPostReward_IdempotentPrecheck(t *testing.T) {
    db, mock, err := sqlmock.New()
    if err != nil { t.Fatalf("error: %v", err) }
    defer db.Close()

    r := gin.Default()
    ledger := services.NewLedgerService(db)
    h := &handlers.RewardHandler{DB: db, Ledger: ledger}
    h.Register(r)

    userID := uuid.New()
    // User exists
    mock.ExpectQuery("SELECT id FROM users").WithArgs(userID).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(userID.String()))
    // Idempotency precheck finds existing
    rewardID := uuid.New()
    journalID := uuid.New()
    mock.ExpectQuery("SELECT id, journal_id, cost_in_inr FROM reward_events WHERE external_id=").
        WithArgs("abc").
        WillReturnRows(sqlmock.NewRows([]string{"id", "journal_id", "cost_in_inr"}).AddRow(rewardID, journalID, 123.4567))

    body := map[string]interface{}{
        "user_id": userID.String(),
        "symbol": "AAPL",
        "quantity": 1.0,
        "external_id": "",
        "timestamp": time.Now().Unix(),
        "reason": "test",
    }
    b, _ := json.Marshal(body)
    req := httptest.NewRequest(http.MethodPost, "/reward", bytes.NewReader(b))
    req.Header.Set("Content-Type", "application/json")
    req.Header.Set("Idempotency-Key", "abc")
    w := httptest.NewRecorder()
    r.ServeHTTP(w, req)

    if w.Code != http.StatusOK {
        t.Fatalf("expected 200, got %d (%s)", w.Code, w.Body.String())
    }
}


