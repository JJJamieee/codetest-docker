package main

import (
	"database/sql"
	"errors"
	"log"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"
)

const (
	maxRetries   = 3
	retryBackoff = 50 * time.Millisecond
)

var ErrUserTransactionAmountLimitExceeded = errors.New("user total transaction amount limit exceeded")
var ErrUnauthorized = errors.New("unauthorized")

type Repository interface {
	InsertTransactionWithLimit(userID int, amount int, description string, apikey string, limit int) error
}

type repository struct {
	DB *sqlx.DB
}

func NewRepo(db *sqlx.DB) Repository {
	return &repository{
		DB: db,
	}
}

func (r *repository) InsertTransactionWithLimit(userID int, amount int, description string, apikey string, limit int) error {
	return r.withRetryTx(func(tx *sqlx.Tx) error {
		// Lock the user row to serialize per-user inserts and avoid deadlocks.
		if _, err := tx.Exec(`
			SELECT id
			FROM users
			WHERE id = ? AND api_key = ?
			FOR UPDATE
		`, userID, apikey); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrUnauthorized
			}
			return err
		}

		var totalAmount int
		if err := tx.Get(&totalAmount, `
			SELECT COALESCE(SUM(amount), 0)
			FROM transactions
			WHERE user_id = ?
		`, userID); err != nil {
			return err
		}

		if totalAmount+amount > limit {
			return ErrUserTransactionAmountLimitExceeded
		}

		_, err := tx.Exec(`
			INSERT INTO transactions (user_id, amount, description)
			VALUES (?, ?, ?)
		`, userID, amount, description)
		if err != nil {
			return err
		}

		return nil
	})
}

func shouldRetry(err error) bool {
	var myErr *mysql.MySQLError
	if errors.As(err, &myErr) {
		return myErr.Number == 1205 || myErr.Number == 1213
	}
	return false
}

func (r *repository) withRetryTx(fn func(tx *sqlx.Tx) error) error {
	for attempt := range maxRetries {
		tx, err := r.DB.Beginx()
		if err != nil {
			return err
		}

		err = fn(tx)
		if err != nil {
			_ = tx.Rollback()
			if shouldRetry(err) && attempt < maxRetries-1 {
				log.Printf("transaction retry %d/%d after error: %v", attempt+1, maxRetries, err)
				time.Sleep(time.Duration(attempt+1) * retryBackoff)
				continue
			}
			return err
		}

		if err = tx.Commit(); err != nil {
			if shouldRetry(err) && attempt < maxRetries-1 {
				_ = tx.Rollback()
				log.Printf("transaction retry %d/%d after commit error: %v", attempt+1, maxRetries, err)
				time.Sleep(time.Duration(attempt+1) * retryBackoff)
				continue
			}
			return err
		}

		return nil
	}
	return errors.New("transaction retry limit exceeded")
}
