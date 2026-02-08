package main

import (
	"io"
	"log"
	"net/http"

	_ "github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"
)

func main() {
	// Database connection
	db, err := sqlx.Connect("mysql", "root@tcp(db:3306)/codetest?parseTime=true")
	if err != nil {
		log.Fatalf("DB connection failed.: %v", err)
	}
	defer db.Close()

	http.HandleFunc("/transactions", func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(w, r.Body); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
	if err := http.ListenAndServe(":8888", nil); err != nil {
		log.Println(err)
	}
}
