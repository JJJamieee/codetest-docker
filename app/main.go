package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/go-playground/validator/v10"
	_ "github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"
)

type RegisterTransactionRequest struct {
	UserID      int    `json:"user_id" validate:"gt=0"`
	Amount      int    `json:"amount" validate:"gt=0"`
	Description string `json:"description" validate:"required,max=256"`
}

const dbConnectTimeout = 10 * time.Second
const maxUserTotalTransactionAmount = 1000

func main() {
	dsn := os.Getenv("MYSQL_DSN")
	if dsn == "" {
		dsn = "root@tcp(127.0.0.1:3306)/codetest"
	}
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
	validate := validator.New()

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
		if errs := validate.Struct(req); errs != nil {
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
