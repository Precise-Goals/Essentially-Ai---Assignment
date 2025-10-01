package handlers

import (
    "net/http"
    "time"

    "database/sql"
    "github.com/gin-gonic/gin"
    "github.com/sirupsen/logrus"
    "github.com/google/uuid"

    "stocky-assignment/services"
)

type CorporateHandler struct {
    DB *sql.DB
    Service *services.CorporateService
}

type splitRequest struct {
    Symbol       string  `json:"symbol"`
    ActionType   string  `json:"action_type"`
    Multiplier   float64 `json:"multiplier"`
    Effective    string  `json:"effective_date"`
}

func (h *CorporateHandler) Register(r *gin.Engine) {
    r.POST("/corporate-action", h.postCorporate)
    r.POST("/corporate-action/apply-history", h.applyHistory)
}

func (h *CorporateHandler) postCorporate(c *gin.Context) {
    var req splitRequest
    if err := c.ShouldBindJSON(&req); err != nil {
        c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON"})
        return
    }
    if req.Symbol == "" || req.ActionType != "split" || req.Multiplier <= 0 || req.Effective == "" {
        c.JSON(http.StatusBadRequest, gin.H{"error": "invalid fields"})
        return
    }
    eff, err := time.Parse("2006-01-02", req.Effective)
    if err != nil {
        c.JSON(http.StatusBadRequest, gin.H{"error": "invalid effective_date"})
        return
    }

    actionID, err := h.Service.ApplySplit(c, req.Symbol, req.Multiplier, eff)
    if err != nil {
        logrus.WithError(err).Error("apply split failed")
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
        return
    }

    c.JSON(http.StatusCreated, gin.H{"action_id": actionID})
}

type historyRequest struct {
    Symbol     string  `json:"symbol"`
    Multiplier float64 `json:"multiplier"`
    Effective  string  `json:"effective_date"`
}

func (h *CorporateHandler) applyHistory(c *gin.Context) {
    var req historyRequest
    if err := c.ShouldBindJSON(&req); err != nil {
        c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON"})
        return
    }
    if req.Symbol == "" || req.Multiplier <= 0 || req.Effective == "" {
        c.JSON(http.StatusBadRequest, gin.H{"error": "invalid fields"})
        return
    }
    eff, err := time.Parse("2006-01-02", req.Effective)
    if err != nil {
        c.JSON(http.StatusBadRequest, gin.H{"error": "invalid effective_date"})
        return
    }

    if err := h.Service.AdjustHistoricalRewards(c, req.Symbol, req.Multiplier, eff); err != nil {
        c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
        return
    }
    c.JSON(http.StatusOK, gin.H{"status": "ok"})
}


