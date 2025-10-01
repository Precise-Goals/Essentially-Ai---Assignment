package models

import (
    "time"

    "github.com/google/uuid"
)

type User struct {
    ID        uuid.UUID `json:"id"`
    Email     string    `json:"email"`
    CreatedAt time.Time `json:"created_at"`
}

type RewardEvent struct {
    ID         uuid.UUID `json:"id"`
    UserID     uuid.UUID `json:"user_id"`
    Symbol     string    `json:"symbol"`
    Quantity   float64   `json:"quantity"`
    ExternalID string    `json:"external_id"`
    Reason     string    `json:"reason"`
    CostInINR  float64   `json:"cost_in_inr"`
    JournalID  uuid.UUID `json:"journal_id"`
    RewardedAt time.Time `json:"rewarded_at"`
    Reversed   bool      `json:"reversed"`
}

type JournalEntry struct {
    ID          uuid.UUID `json:"id"`
    CreatedAt   time.Time `json:"created_at"`
    Description string    `json:"description"`
}

type LedgerPosting struct {
    ID          uuid.UUID `json:"id"`
    JournalID   uuid.UUID `json:"journal_id"`
    Account     string    `json:"account"`
    AmountInINR *float64  `json:"amount_in_inr"`
    Quantity    *float64  `json:"quantity"`
    Symbol      *string   `json:"symbol"`
}

type Holding struct {
    UserID   uuid.UUID `json:"user_id"`
    Symbol   string    `json:"symbol"`
    Quantity float64   `json:"quantity"`
}

type Price struct {
    Symbol    string    `json:"symbol"`
    PriceINR  float64   `json:"price_inr"`
    FetchedAt time.Time `json:"fetched_at"`
}

type CorporateAction struct {
    ID          uuid.UUID `json:"id"`
    Symbol      string    `json:"symbol"`
    ActionType  string    `json:"action_type"`
    Multiplier  float64   `json:"multiplier"`
    EffectiveAt time.Time `json:"effective_date"`
}


