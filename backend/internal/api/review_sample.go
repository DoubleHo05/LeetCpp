package api

import (
	"bytes"
	"crypto/sha256"
	"sort"
)

// Rank server-generated verdict IDs within their lab. The same population
// produces the same draw across requests, workers and server restarts.
func sampleReviewQueue(labID string, items []ReviewItem) []ReviewItem {
	type candidate struct {
		index int
		rank  [sha256.Size]byte
	}
	var passes []candidate
	for i, item := range items {
		if item.Verdict == "pass" {
			rank := sha256.Sum256([]byte(labID + "\x00" + item.VerdictID))
			passes = append(passes, candidate{i, rank})
		}
	}
	sort.Slice(passes, func(i, j int) bool {
		return bytes.Compare(passes[i].rank[:], passes[j].rank[:]) < 0
	})
	selected := make(map[int]bool)
	for _, pass := range passes[:(len(passes)+9)/10] {
		selected[pass.index] = true
	}
	queue := make([]ReviewItem, 0, len(items)-len(passes)+len(selected))
	for i, item := range items {
		if item.Verdict != "pass" || selected[i] {
			queue = append(queue, item)
		}
	}
	return queue
}
