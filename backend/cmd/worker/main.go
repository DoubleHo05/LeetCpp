package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/DoubleHo05/LeetCpp/backend/internal/api"
	"github.com/DoubleHo05/LeetCpp/backend/internal/appdb"
	"github.com/DoubleHo05/LeetCpp/backend/internal/modeljudge"
	"github.com/DoubleHo05/LeetCpp/backend/internal/sandbox"
	"github.com/DoubleHo05/LeetCpp/backend/internal/worker"
)

func main() {
	log.Println("LeeTKOB worker starting...")

	db, err := appdb.Open()
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	store := api.NewPostgresStore(db)

	client, err := modeljudge.ConfiguredClient()
	if err != nil {
		log.Fatal(err)
	}

	judge := modeljudge.NewSemanticJudge(store, client, 15*time.Second)
	w := worker.NewWorker(store, judge, sandbox.NewRunner(sandbox.DefaultConfig()), 100*time.Millisecond)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	log.Println("LeeTKOB worker running, listening for jobs...")
	w.Run(ctx)
	log.Println("LeeTKOB worker shut down gracefully.")
}
