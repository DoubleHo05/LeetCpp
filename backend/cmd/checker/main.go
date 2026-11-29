package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/DoubleHo05/LeetCpp/backend/internal/api"
	"github.com/DoubleHo05/LeetCpp/backend/internal/modeljudge"
)

type prediction struct {
	Solution   string             `json:"solution"`
	Constraint string             `json:"constraint"`
	Verdict    string             `json:"verdict"`
	Evidence   []api.EvidenceLine `json:"evidence"`
}

type pair struct {
	solution, constraint string
}

// pacedClient spaces calls to keep an evaluation within its provider rate limit.
type pacedClient struct {
	client   modeljudge.LLMClient
	interval time.Duration
	lastCall time.Time
}

func (p *pacedClient) Call(ctx context.Context, system, user string) (*modeljudge.ModelRawResponse, error) {
	if wait := time.Until(p.lastCall.Add(p.interval)); wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	p.lastCall = time.Now()
	return p.client.Call(ctx, system, user)
}

func completedPairs(path string) (map[pair]bool, error) {
	complete := make(map[pair]bool)
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return complete, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	for {
		var p prediction
		if err := decoder.Decode(&p); err != nil {
			if err == io.EOF {
				return complete, nil
			}
			return nil, err
		}
		key := pair{p.Solution, p.Constraint}
		if p.Solution == "" || p.Constraint == "" || complete[key] ||
			(p.Verdict != "pass" && p.Verdict != "violation" && p.Verdict != "unsure") {
			return nil, fmt.Errorf("invalid or duplicate checkpoint prediction %s/%s", key.solution, key.constraint)
		}
		complete[key] = true
	}
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(args []string) (err error) {
	if len(args) < 1 || len(args) > 3 {
		return errors.New("usage: checker <dataset_folder> [predictions.jsonl] [model-calls.jsonl]")
	}
	output := "predictions.jsonl"
	if len(args) >= 2 {
		output = args[1]
	}
	client, err := modeljudge.ConfiguredClient()
	if err != nil {
		return err
	}

	if interval := os.Getenv("CHECKER_MODEL_INTERVAL"); interval != "" && client != nil {
		delay, err := time.ParseDuration(interval)
		if err != nil || delay <= 0 {
			return errors.New("CHECKER_MODEL_INTERVAL must be a positive duration")
		}
		client = &pacedClient{client: client, interval: delay}
	}

	dataset := filepath.Clean(args[0])
	var problems []string
	err = filepath.WalkDir(dataset, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() && entry.Name() == "constraints.json" {
			problems = append(problems, filepath.Dir(path))
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(problems) == 0 {
		return fmt.Errorf("no problem constraints found in %s", dataset)
	}

	flags := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	complete := make(map[pair]bool)
	if os.Getenv("CHECKER_RESUME") == "1" {
		if client == nil || len(args) != 3 {
			return errors.New("CHECKER_RESUME requires model-on mode and explicit prediction and call log paths")
		}
		complete, err = completedPairs(output)
		if err != nil {
			return fmt.Errorf("read prediction checkpoint: %w", err)
		}
		if len(complete) != 0 {
			if _, err := os.Stat(args[2]); err != nil {
				return fmt.Errorf("read call log checkpoint: %w", err)
			}
		}
		flags = os.O_WRONLY | os.O_CREATE | os.O_APPEND
	}

	logPath := output + ".calls.jsonl"
	if len(args) == 3 {
		logPath = args[2]
	}
	if filepath.Clean(logPath) == filepath.Clean(output) {
		return errors.New("predictions and call log must be different files")
	}
	predictions, err := os.OpenFile(output, flags, 0644)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, predictions.Close()) }()
	var audit *json.Encoder
	if client != nil || len(args) == 3 {
		calls, err := os.OpenFile(logPath, flags, 0644)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, calls.Close()) }()
		audit = json.NewEncoder(calls)
	}

	writer := json.NewEncoder(predictions)
	writer.SetEscapeHTML(false)
	for _, problem := range problems {
		solutions := problem
		if filepath.Dir(problem) == filepath.Join(dataset, "problems") {
			solutions = filepath.Join(dataset, "solutions", filepath.Base(problem))
		}
		if err := processProblem(problem, solutions, client, writer, audit, complete); err != nil {
			return fmt.Errorf("%s: %w", problem, err)
		}
	}
	if len(complete) != 0 {
		return errors.New("checkpoint contains predictions from outside the current dataset")
	}
	return nil
}

func processProblem(problem, solutions string, client modeljudge.LLMClient, writer, audit *json.Encoder, complete map[pair]bool) error {
	data, err := os.ReadFile(filepath.Join(problem, "constraints.json"))
	if err != nil {
		return err
	}
	var constraints []*api.Constraint
	if err := json.Unmarshal(data, &constraints); err != nil {
		return err
	}
	if len(constraints) == 0 {
		return errors.New("expected at least one constraint")
	}
	for _, constraint := range constraints {
		if constraint == nil || constraint.ID == "" || strings.TrimSpace(constraint.Text) == "" {
			return errors.New("each constraint must have an ID and text")
		}
	}
	statement, err := os.ReadFile(filepath.Join(problem, "statement.md"))
	if err != nil {
		return err
	}

	problemID := filepath.Base(problem)
	entries, err := os.ReadDir(solutions)
	if err != nil {
		return err
	}
	count := 0
	for _, entry := range entries {
		ext := filepath.Ext(entry.Name())
		if entry.IsDir() || !strings.EqualFold(ext, ".cpp") {
			continue
		}
		count++
		solutionID := problemID + "/" + strings.TrimSuffix(entry.Name(), ext)
		code, err := os.ReadFile(filepath.Join(solutions, entry.Name()))
		if err != nil {
			return err
		}
		store := api.NewInMemoryStore()
		store.AddLab(&api.Lab{ID: problemID, Statement: string(statement)})
		judge := modeljudge.NewSemanticJudge(store, client, 15*time.Second)
		sub := &api.Submission{ID: solutionID, LabID: problemID, Code: string(code)}
		for _, constraint := range constraints {
			key := pair{solutionID, constraint.ID}
			if complete[key] {
				delete(complete, key)
				continue
			}
			verdicts, err := judge.JudgeSubmission(context.Background(), sub, []*api.Constraint{constraint})
			if err != nil {
				return err
			}
			calls := store.ListModelCallLogs()
			if len(calls) == 0 || len(verdicts) != 1 {
				return fmt.Errorf("missing verdict or audit for %s/%s", solutionID, constraint.ID)
			}
			call := calls[len(calls)-1]
			if audit != nil {
				if err := audit.Encode(call); err != nil {
					return err
				}
			}
			if client != nil && (strings.HasPrefix(call.SkippedReason, "model_error:") || call.ProviderRequestID == "") {
				return fmt.Errorf("missing successful provider request for %s/%s: %s", solutionID, constraint.ID, call.SkippedReason)
			}
			verdict := verdicts[0]
			if err := writer.Encode(prediction{
				Solution: solutionID, Constraint: verdict.ConstraintID, Verdict: verdict.Verdict,
				Evidence: append([]api.EvidenceLine{}, verdict.Evidence...),
			}); err != nil {
				return err
			}
		}

	}
	if count == 0 {
		return errors.New("expected at least one C++ solution")
	}
	return nil
}
