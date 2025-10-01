package db

import (
    "database/sql"
    "os"

    _ "github.com/lib/pq"
    "github.com/joho/godotenv"
    "github.com/sirupsen/logrus"
)

// Connect loads environment from .env (if present), reads POSTGRES_DSN, opens a DB connection,
// pings it, and returns the *sql.DB. It logs basic lifecycle messages with logrus.
func Connect() (*sql.DB, error) {
    // Load .env if present; ignore error to allow environments without .env
    _ = godotenv.Load()

    dsn := os.Getenv("POSTGRES_DSN")
    if dsn == "" {
        logrus.Warn("POSTGRES_DSN is empty; database connection may fail")
    }

    logrus.WithField("driver", "postgres").Info("opening database connection")
    db, err := sql.Open("postgres", dsn)
    if err != nil {
        logrus.WithError(err).Error("failed to open database")
        return nil, err
    }

    if err := db.Ping(); err != nil {
        logrus.WithError(err).Error("database ping failed")
        // Close on ping failure to avoid leaking connections
        _ = db.Close()
        return nil, err
    }

    logrus.Info("database connection established successfully")
    return db, nil
}


