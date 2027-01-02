package resolver

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Node struct {
	ID       ids.CategoryID
	ParentID *ids.CategoryID
	Name     string
}

type TaxonomyReader interface {
	CategoryTree(ctx context.Context) ([]Node, error)
}

type Via string

const (
	ViaExact Via = "EXACT"

	ViaSynonym Via = "SYNONYM"
)

type Match struct {
	CategoryID ids.CategoryID
	Name       string

	Path string
	Via  Via

	RootID   ids.CategoryID
	RootName string

	Leaf bool
}

type Resolution struct {
	BuyerTerm string
	Matches   []Match
}

const (
	TreeTTL = 30 * time.Second

	LoadTimeout = 30 * time.Second

	RetryBackoff = 10 * time.Second
)

//go:embed synonyms.json
var embeddedSynonyms []byte

type Synonyms map[string][]string

type synonymFile struct {
	Synonyms map[string][]string `json:"synonyms"`
}

func LoadSynonyms(data []byte) (Synonyms, error) {
	var f synonymFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("resolver：解 synonyms.json：%w", err)
	}
	out := make(Synonyms, len(f.Synonyms))
	for term, targets := range f.Synonyms {
		if term == "" || normalize(term) != term {
			return nil, fmt.Errorf("resolver：同義詞 %q 必須是正規化形式且非空", term)
		}
		if len(targets) == 0 {
			return nil, fmt.Errorf("resolver：同義詞 %q 沒有目標", term)
		}
		for _, t := range targets {
			if strings.TrimSpace(t) == "" {
				return nil, fmt.Errorf("resolver：同義詞 %q 有空的目標", term)
			}
			if normalize(t) == term {
				return nil, fmt.Errorf("resolver：同義詞 %q 指向自己", term)
			}
		}
		out[term] = targets
	}
	return out, nil
}

func EmbeddedSynonyms() Synonyms {
	s, err := LoadSynonyms(embeddedSynonyms)
	if err != nil {
		panic(err)
	}
	return s
}

type Resolver struct {
	reader   TaxonomyReader
	synonyms Synonyms
	now      func() time.Time

	mu         sync.Mutex
	tree       *index
	loading    *treeLoad
	loadedAt   time.Time
	readStart  time.Time
	retryAfter time.Time
	lastErr    error

	beforeWait func()
}

func New(reader TaxonomyReader, syn Synonyms, now func() time.Time) *Resolver {
	return &Resolver{reader: reader, synonyms: syn, now: now}
}

var ErrEmptyTerm = errors.New("resolver：用詞是空的")

func (r *Resolver) Resolve(ctx context.Context, term string) (Resolution, error) {
	buyerTerm := strings.TrimSpace(term)
	if buyerTerm == "" {
		return Resolution{}, ErrEmptyTerm
	}
	idx, err := r.index(ctx)
	if err != nil {
		return Resolution{}, err
	}
	res := Resolution{BuyerTerm: buyerTerm}
	if m := idx.byName(normalize(buyerTerm), ViaExact); len(m) > 0 {
		res.Matches = m
		return res, nil
	}
	for _, target := range r.synonyms[normalize(buyerTerm)] {
		res.Matches = append(res.Matches, idx.byName(normalize(target), ViaSynonym)...)
	}
	return res, nil
}

func (r *Resolver) Leaves(ctx context.Context, rootID ids.CategoryID) ([]Match, error) {
	idx, err := r.index(ctx)
	if err != nil {
		return nil, err
	}
	var out []Match
	for _, id := range idx.order {
		n := idx.nodes[id]
		if n.ID == rootID || idx.hasChild[n.ID] {
			continue
		}
		if m := idx.match(n, ViaExact); m.RootID == rootID {
			out = append(out, m)
		}
	}
	return out, nil
}

func (r *Resolver) Leaf(ctx context.Context, categoryID ids.CategoryID) (Match, bool, error) {
	idx, err := r.index(ctx)
	if err != nil {
		return Match{}, false, err
	}
	return leafIn(idx, categoryID)
}

func (r *Resolver) LeafAsOf(ctx context.Context, categoryID ids.CategoryID, notBefore time.Time) (Match, bool, error) {
	idx, err := r.indexAsOf(ctx, notBefore)
	if err != nil {
		return Match{}, false, err
	}
	return leafIn(idx, categoryID)
}

func leafIn(idx *index, categoryID ids.CategoryID) (Match, bool, error) {
	n, ok := idx.nodes[categoryID]
	if !ok || idx.hasChild[n.ID] {
		return Match{}, false, nil
	}
	return idx.match(n, ViaExact), true, nil
}

func (r *Resolver) indexAsOf(ctx context.Context, notBefore time.Time) (*index, error) {
	for {
		r.mu.Lock()
		now := r.now()
		if r.tree != nil && now.Sub(r.loadedAt) < TreeTTL && !r.readStart.Before(notBefore) {
			idx := r.tree
			r.mu.Unlock()
			return idx, nil
		}
		l := r.loading
		if l == nil {
			if now.Before(r.retryAfter) {
				err := r.lastErr
				r.mu.Unlock()
				return nil, fmt.Errorf("resolver：讀分類樹：%w", err)
			}
			l = r.startLoadLocked(ctx)
		}
		r.mu.Unlock()
		select {
		case <-l.done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		if l.err != nil {
			return nil, fmt.Errorf("resolver：讀分類樹：%w", l.err)
		}
		if !l.started.Before(notBefore) {
			r.mu.Lock()
			idx := r.tree
			r.mu.Unlock()
			return idx, nil
		}
	}
}

type treeLoad struct {
	done    chan struct{}
	err     error
	started time.Time
}

func (r *Resolver) index(ctx context.Context) (*index, error) {
	r.mu.Lock()
	now := r.now()
	if r.tree != nil {
		idx := r.tree
		if now.Sub(r.loadedAt) >= TreeTTL && r.loading == nil && !now.Before(r.retryAfter) {
			r.startLoadLocked(ctx)
		}
		r.mu.Unlock()
		return idx, nil
	}
	l := r.loading
	if l == nil {
		if now.Before(r.retryAfter) {
			err := r.lastErr
			r.mu.Unlock()
			return nil, fmt.Errorf("resolver：讀分類樹：%w", err)
		}
		l = r.startLoadLocked(ctx)
	}
	r.mu.Unlock()

	if r.beforeWait != nil {
		r.beforeWait()
	}
	select {
	case <-l.done:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	r.mu.Lock()
	idx := r.tree
	r.mu.Unlock()
	if l.err != nil {
		return nil, fmt.Errorf("resolver：讀分類樹：%w", l.err)
	}
	return idx, nil
}

func (r *Resolver) startLoadLocked(ctx context.Context) *treeLoad {
	l := &treeLoad{done: make(chan struct{}), started: r.now()}
	r.loading = l
	go r.load(context.WithoutCancel(ctx), l)
	return l
}

func (r *Resolver) load(ctx context.Context, l *treeLoad) {
	var idx *index
	err := func() (err error) {
		defer func() {
			if p := recover(); p != nil {
				err = fmt.Errorf("讀取時 panic：%v", p)
			}
		}()
		ctx, cancel := context.WithTimeout(ctx, LoadTimeout)
		defer cancel()
		nodes, err := r.reader.CategoryTree(ctx)
		if err != nil {
			return err
		}
		idx = buildIndex(nodes)
		return nil
	}()
	r.mu.Lock()
	now := r.now()
	if err == nil {
		r.tree = idx
		r.loadedAt = now
		r.readStart = l.started
		r.retryAfter = time.Time{}
		r.lastErr = nil
	} else {
		r.retryAfter = now.Add(RetryBackoff)
		r.lastErr = err
	}
	r.loading = nil
	l.err = err
	r.mu.Unlock()
	close(l.done)
}

type index struct {
	nodes    map[ids.CategoryID]Node
	byNorm   map[string][]ids.CategoryID
	order    []ids.CategoryID
	hasChild map[ids.CategoryID]bool
}

func buildIndex(nodes []Node) *index {
	idx := &index{nodes: make(map[ids.CategoryID]Node, len(nodes)), byNorm: map[string][]ids.CategoryID{}, hasChild: map[ids.CategoryID]bool{}}
	for _, n := range nodes {
		idx.nodes[n.ID] = n
		idx.order = append(idx.order, n.ID)
	}
	for _, n := range nodes {
		if n.ParentID != nil {
			idx.hasChild[*n.ParentID] = true
		}
		k := normalize(n.Name)
		idx.byNorm[k] = append(idx.byNorm[k], n.ID)
	}
	return idx
}

func (x *index) byName(key string, via Via) []Match {
	var out []Match
	for _, id := range x.byNorm[key] {
		out = append(out, x.match(x.nodes[id], via))
	}
	return out
}

func (x *index) match(n Node, via Via) Match {
	root := x.root(n)
	return Match{CategoryID: n.ID, Name: n.Name, Path: x.path(n), Via: via, RootID: root.ID, RootName: root.Name, Leaf: !x.hasChild[n.ID]}
}

func (x *index) root(n Node) Node {
	seen := map[ids.CategoryID]bool{n.ID: true}
	for n.ParentID != nil && !seen[*n.ParentID] {
		parent, ok := x.nodes[*n.ParentID]
		if !ok {
			break
		}
		seen[parent.ID] = true
		n = parent
	}
	return n
}

func (x *index) path(n Node) string {
	parts := []string{n.Name}
	seen := map[ids.CategoryID]bool{n.ID: true}
	for p := n.ParentID; p != nil && !seen[*p]; {
		parent, ok := x.nodes[*p]
		if !ok {
			break
		}
		seen[*p] = true
		parts = append([]string{parent.Name}, parts...)
		p = parent.ParentID
	}
	return strings.Join(parts, " > ")
}

func normalize(s string) string {
	s = norm.NFKC.String(s)
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, s)
}
