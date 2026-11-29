package main

import (
	"log"

	"github.com/DoubleHo05/LeetCpp/backend/internal/appdb"
	"github.com/DoubleHo05/LeetCpp/backend/migrations"
)

func main() {
	db, err := appdb.Open()
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := migrations.Apply(db); err != nil {
		log.Fatal(err)
	}
}
