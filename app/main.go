package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"
)

type RegisterTransactionRequest struct {
	UserID      int    `json:"user_id"`
	Amount      int    `json:"amount"`
	Description string `json:"description"`
}

const dbConnectTimeout = 10 * time.Second
const maxUserTotalTransactionAmount = 1000

func main() {
	// Database connection
	dsn := "root@tcp(db:3306)/codetest?parseTime=true"
	var db *sqlx.DB
	var err error
	deadline := time.Now().Add(dbConnectTimeout)
	for {
		db, err = sqlx.Connect("mysql", dsn)
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			log.Fatalf("DB connection failed.: %v", err)
		}
		time.Sleep(1 * time.Second)
	}
	defer db.Close()

	repo := NewRepo(db)

	http.HandleFunc("/transactions", func(w http.ResponseWriter, r *http.Request) {
		apikey := r.Header.Get("apikey")
		if apikey == "" {
			http.Error(w, "missing apikey", http.StatusUnauthorized)
			return
		}

		var req RegisterTransactionRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}

		err := repo.InsertTransactionWithLimit(req.UserID, req.Amount, req.Description, apikey, maxUserTotalTransactionAmount)
		if err != nil {
			if errors.Is(err, ErrUserTransactionAmountLimitExceeded) {
				http.Error(w, err.Error(), http.StatusPaymentRequired)
				return
			} else if errors.Is(err, ErrUnauthorized) {
				http.Error(w, err.Error(), http.StatusUnauthorized)
				return
			}

			http.Error(w, "internal error", http.StatusInternalServerError)
			log.Println(err)
			return
		}

		w.WriteHeader(http.StatusCreated)

	})
	if err := http.ListenAndServe(":8888", nil); err != nil {
		log.Println(err)
	}
}
