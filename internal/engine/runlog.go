package engine

import (
	"crypto/rand"
	"encoding/hex"
	"sync"

	"github.com/wblech/lazyreq/internal/engine/save"
)

// maxRuns is how many executions the log keeps for save.
const maxRuns = 50

// RunRecord is one remembered execution.
//
//	rec := engine.RunRecord{ID: "r_7f3a", Source: src}
type RunRecord struct {
	ID     string
	Source save.Source
}

// RunLog remembers the most recent executions of a session so the AI can
// save one by run_id. It is safe for concurrent use.
//
//	log := engine.NewRunLog()
//	id := log.Add(src) // "r_7f3a"
type RunLog struct {
	mu      sync.Mutex
	records []RunRecord
}

// NewRunLog returns an empty log.
// Example: runs := engine.NewRunLog().
func NewRunLog() *RunLog { return &RunLog{} }

// Add stores src under a fresh "r_" + 4 hex id, unique among the active
// records, dropping the oldest record beyond 50, and returns the id.
// Example: id := log.Add(save.Source{Collection: "aud", Status: 200}).
func (l *RunLog) Add(src save.Source) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	id := l.freshID()
	l.records = append(l.records, RunRecord{ID: id, Source: src})
	if len(l.records) > maxRuns {
		l.records = l.records[1:]
	}
	return id
}

// Get returns the execution stored under id.
// Example: src, ok := log.Get("r_7f3a").
func (l *RunLog) Get(id string) (save.Source, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, r := range l.records {
		if r.ID == id {
			return r.Source, true
		}
	}
	return save.Source{}, false
}

// freshID draws random ids until one is unused; the caller holds the lock.
func (l *RunLog) freshID() string {
	for {
		var b [2]byte
		_, _ = rand.Read(b[:])
		id := "r_" + hex.EncodeToString(b[:])
		if !l.has(id) {
			return id
		}
	}
}

func (l *RunLog) has(id string) bool {
	for _, r := range l.records {
		if r.ID == id {
			return true
		}
	}
	return false
}
