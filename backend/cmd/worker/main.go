package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/DoubleHo05/LeetCpp/backend/internal/api"
	"github.com/DoubleHo05/LeetCpp/backend/internal/modeljudge"
	"github.com/DoubleHo05/LeetCpp/backend/internal/worker"
)

func main() {
	log.Println("LeeTKOB worker starting...")

	store := api.NewInMemoryStore()

	var client modeljudge.LLMClient
	apiKey := os.Getenv("MODEL_API_KEY")
	if apiKey != "" {
		client = modeljudge.NewRealModelClient("", apiKey, "gemini-1.5-flash")
	} else {
		client = &modeljudge.FakeModelClient{}
	}

	judge := modeljudge.NewSemanticJudge(store, client, 15*time.Second)
	w := worker.NewWorker(store, judge, 100*time.Millisecond)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	log.Println("LeeTKOB worker running, listening for jobs...")
	w.Run(ctx)
	log.Println("LeeTKOB worker shut down gracefully.")
}
