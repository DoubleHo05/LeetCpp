package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/DoubleHo05/LeetCpp/backend/internal/api"
	"github.com/DoubleHo05/LeetCpp/backend/internal/hardrules"
	"github.com/DoubleHo05/LeetCpp/backend/internal/modeljudge"
)

// PredictionLine represents a single line in predictions.jsonl
type PredictionLine struct {
	Solution   string             `json:"solution"`
	Constraint string             `json:"constraint"`
	Verdict    string             `json:"verdict"`
	Evidence   []api.EvidenceLine `json:"evidence"`
}

type ConstraintItem struct {
	ID        string  `json:"id"`
	Text      string  `json:"text"`
	Deduction float64 `json:"deduction,omitempty"`
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: checker <dataset_folder> [output_file]")
		os.Exit(1)
	}

	datasetDir := os.Args[1]
	outputFile := "predictions.jsonl"
	if len(os.Args) >= 3 {
		outputFile = os.Args[2]
	}

	modelOff := os.Getenv("MODEL_OFF") == "1"
	apiKey := os.Getenv("MODEL_API_KEY")

	engine := hardrules.NewEngine()

	var llmClient modeljudge.LLMClient
	if !modelOff && apiKey != "" {
		llmClient = modeljudge.NewRealModelClient("", apiKey, "gemini-1.5-flash")
	}

	outF, err := os.Create(outputFile)
	if err != nil {
		log.Fatalf("failed to create output file: %v", err)
	}
	defer outF.Close()

	// Walk problem folders inside datasetDir
	entries, err := os.ReadDir(datasetDir)
	if err != nil {
		log.Fatalf("failed to read dataset folder: %v", err)
	}

	// Check if datasetDir directly contains statement.md or constraints.json
	hasDirectConstraints := false
	for _, e := range entries {
		if e.Name() == "constraints.json" {
			hasDirectConstraints = true
			break
		}
	}

	if hasDirectConstraints {
		// Single problem directly in datasetDir
		baseName := filepath.Base(datasetDir)
		processProblem(datasetDir, baseName, engine, llmClient, modelOff, outF)
	} else {
		// Multiple problem subdirectories
		for _, e := range entries {
			if e.IsDir() {
				probDir := filepath.Join(datasetDir, e.Name())
				processProblem(probDir, e.Name(), engine, llmClient, modelOff, outF)
			}
		}
	}

	log.Printf("Evaluation complete. Predictions written to %s", outputFile)
}

func processProblem(probDir, probName string, engine *hardrules.Engine, client modeljudge.LLMClient, modelOff bool, out io.Writer) {
	// Read constraints.json
	constraintsPath := filepath.Join(probDir, "constraints.json")
	cBytes, err := os.ReadFile(constraintsPath)
	if err != nil {
		return // Not a problem directory
	}

	var constraints []ConstraintItem
	if err := json.Unmarshal(cBytes, &constraints); err != nil {
		log.Printf("error parsing %s: %v", constraintsPath, err)
		return
	}

	// Read statement.md if present
	statement := ""
	stmtBytes, _ := os.ReadFile(filepath.Join(probDir, "statement.md"))
	if len(stmtBytes) > 0 {
		statement = string(stmtBytes)
	}

	// Find all .cpp files
	files, err := os.ReadDir(probDir)
	if err != nil {
		return
	}

	var cppFiles []string
	for _, f := range files {
		if !f.IsDir() && strings.HasSuffix(strings.ToLower(f.Name()), ".cpp") {
			cppFiles = append(cppFiles, f.Name())
		}
	}
	sort.Strings(cppFiles)

	for _, cppFile := range cppFiles {
		solName := strings.TrimSuffix(cppFile, filepath.Ext(cppFile))
		solID := fmt.Sprintf("%s/%s", probName, solName)

		codeBytes, err := os.ReadFile(filepath.Join(probDir, cppFile))
		if err != nil {
			continue
		}
		code := string(codeBytes)

		for _, c := range constraints {
			// 1. Hard rules check
			ruleRes, decided := engine.EvaluateConstraint(code, c.Text)
			if decided {
				ev := ruleRes.Evidence
				if ev == nil {
					ev = []api.EvidenceLine{}
				}
				writePrediction(out, PredictionLine{
					Solution:   solID,
					Constraint: c.ID,
					Verdict:    ruleRes.Verdict,
					Evidence:   ev,
				})
				continue
			}

			// 2. Semantic constraints with MODEL_OFF=1 or no client
			if modelOff || client == nil {
				writePrediction(out, PredictionLine{
					Solution:   solID,
					Constraint: c.ID,
					Verdict:    "unsure",
					Evidence:   []api.EvidenceLine{},
				})
				continue
			}

			// 3. Model judge
			cleanedCode := modeljudge.CleanCodeAndStripComments(code)
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)

			sysPrompt := `You are an automated C++ code constraint review judge.
Return ONLY a JSON object:
{"constraint":"` + c.ID + `","verdict":"pass"|"violation"|"unsure","evidence":[{"line":N,"text":"exact code line"}]}`

			userPrompt := fmt.Sprintf("Statement:\n%s\n\nConstraint %s: %s\n\nCode:\n%s", statement, c.ID, c.Text, cleanedCode)

			resp, err := client.Call(ctx, sysPrompt, userPrompt)
			cancel()

			verdictStr := "unsure"
			var validatedEv []api.EvidenceLine

			if err == nil && resp != nil {
				verdictStr, validatedEv = modeljudge.ValidateModelOutput(resp.RawText, code, c.ID)
			}
			if validatedEv == nil {
				validatedEv = []api.EvidenceLine{}
			}

			writePrediction(out, PredictionLine{
				Solution:   solID,
				Constraint: c.ID,
				Verdict:    verdictStr,
				Evidence:   validatedEv,
			})
		}
	}
}

func writePrediction(w io.Writer, p PredictionLine) {
	bytes, _ := json.Marshal(p)
	_, _ = w.Write(append(bytes, '\n'))
}
