package lockorder

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/Will413028/hawkr/backend/internal/platform/pgtree"
)

const summaryEnv = "HAWKR_LOCK_SUMMARY"

type TxTouch struct {
	Schema    string `json:"schema"`
	Table     string `json:"table"`
	Kind      string `json:"kind"`
	Statement string `json:"statement"`
	Site      string `json:"site"`
}

type txSummary struct {
	Begin   string    `json:"begin"`
	Outcome string    `json:"outcome"`
	Locks   []TxTouch `json:"locks"`
	Inserts []TxTouch `json:"inserts"`
}

type summaryWriter struct {
	path string
	mu   sync.Mutex
	seen map[string]bool
}

var processSummary = sync.OnceValue(func() *summaryWriter {
	return newSummaryWriter(os.Getenv(summaryEnv))
})

func newSummaryWriter(path string) *summaryWriter {
	if path == "" {
		return nil
	}
	return &summaryWriter{path: path, seen: map[string]bool{}}
}

func (w *summaryWriter) write(s txSummary) error {
	line, err := json.Marshal(s)
	if err != nil {
		return fmt.Errorf("lockorder：彙總：%w", err)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.seen[string(line)] {
		return nil
	}
	f, err := os.OpenFile(w.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("lockorder：開啟彙總檔：%w", err)
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		_ = f.Close()
		return fmt.Errorf("lockorder：寫入彙總檔：%w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("lockorder：關閉彙總檔：%w", err)
	}
	w.seen[string(line)] = true
	return nil
}

func addTouch(list []TxTouch, l Lock, sql string) []TxTouch {
	if _, ok := Rank(l.Schema); !ok {
		return list
	}
	if slices.ContainsFunc(list, func(t TxTouch) bool {
		return t.Schema == l.Schema && t.Table == l.Table && t.Kind == l.Kind
	}) {
		return list
	}
	return append(list, TxTouch{Schema: l.Schema, Table: l.Table, Kind: l.Kind, Statement: statementName(sql), Site: callSite()})
}

var classifiedInserts sync.Map

func plainInserts(sql string) ([]Lock, error) {
	if v, ok := classifiedInserts.Load(sql); ok {
		return v.([]Lock), nil
	}
	var out []Lock
	if strings.Contains(strings.ToLower(sql), "insert") {
		tree, err := pgtree.Parse(sql)
		if err != nil {
			return nil, fmt.Errorf("lockorder：%w", err)
		}
		pgtree.Walk(tree, func(v map[string]any) {
			if s, ok := v["InsertStmt"].(map[string]any); ok {
				oc, _ := s["onConflictClause"].(map[string]any)
				addRelation(s["relation"], "INSERT", oc["action"] == "ONCONFLICT_NOTHING", &out)
			}
		})
	}
	classifiedInserts.Store(sql, out)
	return out, nil
}
