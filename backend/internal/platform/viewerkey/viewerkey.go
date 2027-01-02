package viewerkey

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
	"github.com/Will413028/hawkr/backend/internal/platform/viewerkey/internal/store"
)

//go:embed db/migrations/*.sql db/migrations/atlas.sum
var migrationFiles embed.FS

const Schema = "viewerkey"

const (
	saltSize      = 32
	purgeInterval = time.Hour
)

func Migrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "db/migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

type Purpose string

const (
	PurposePostView    Purpose = "post_view"
	PurposeProductView Purpose = "product_view"
)

var botTokens = []string{"bot", "crawl", "spider", "slurp", "facebookexternalhit"}

func DeclaredBot(userAgent string) bool {
	ua := strings.ReplaceAll(strings.ToLower(userAgent), "cubot", "")
	return slices.ContainsFunc(botTokens, func(token string) bool { return strings.Contains(ua, token) })
}

type Visitor struct {
	AccountID ids.AccountID
	IP        string
	UserAgent string
}

type Key struct {
	Day time.Time
	Sum []byte
}

type Deps struct {
	DB  *db.DB
	Now func() time.Time
}

type Store struct{ d Deps }

func NewStore(d Deps) *Store {
	if d.DB == nil || d.Now == nil {
		panic("viewerkey: missing dependency")
	}
	return &Store{d: d}
}

func (s *Store) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func (s *Store) today() time.Time { return twtime.Day(s.d.Now().UTC()) }

func (s *Store) Key(ctx context.Context, purpose Purpose, contentID string, v Visitor) (Key, error) {
	day := s.today()
	salt, err := s.salt(ctx, day)
	if err != nil {
		return Key{}, err
	}
	return Key{Day: day, Sum: digest(salt, purpose, contentID, v)}, nil
}

func (s *Store) salt(ctx context.Context, day time.Time) ([]byte, error) {
	q := s.q(ctx)
	salt, err := q.GetSalt(ctx, day)
	if err == nil {
		return salt, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("viewerkey：讀取 salt：%w", err)
	}
	fresh := make([]byte, saltSize)
	if _, err := rand.Read(fresh); err != nil {
		return nil, fmt.Errorf("viewerkey：產生 salt：%w", err)
	}
	if err := q.InsertSalt(ctx, store.InsertSaltParams{SaltDay: day, Salt: fresh}); err != nil {
		return nil, fmt.Errorf("viewerkey：寫入 salt：%w", err)
	}
	salt, err = q.GetSalt(ctx, day)
	if err != nil {
		return nil, fmt.Errorf("viewerkey：讀取 salt：%w", err)
	}
	return salt, nil
}

func digest(salt []byte, purpose Purpose, contentID string, v Visitor) []byte {
	fields := []string{string(purpose), contentID}
	if !v.AccountID.IsZero() {
		fields = append(fields, "account", v.AccountID.String())
	} else {
		fields = append(fields, "visitor", v.IP, v.UserAgent)
	}
	mac := hmac.New(sha256.New, salt)
	var size [8]byte
	for _, f := range fields {
		binary.BigEndian.PutUint64(size[:], uint64(len(f)))
		mac.Write(size[:])
		mac.Write([]byte(f))
	}
	return mac.Sum(nil)
}

func (s *Store) Purge(ctx context.Context) (int64, error) {
	n, err := s.q(ctx).DeleteSaltsBefore(ctx, s.today())
	if err != nil {
		return 0, fmt.Errorf("viewerkey：清除過期的 salt：%w", err)
	}
	return n, nil
}

type PurgeArgs struct{}

func (PurgeArgs) Kind() string { return "viewerkey.purge" }

func (PurgeArgs) InsertOpts() river.InsertOpts { return jobs.SweepOpts(purgeInterval / 2) }

type purgeWorker struct {
	river.WorkerDefaults[PurgeArgs]
	store *Store
}

func (w *purgeWorker) Work(ctx context.Context, _ *river.Job[PurgeArgs]) error {
	_, err := w.store.Purge(ctx)
	return err
}

func (w *purgeWorker) Timeout(*river.Job[PurgeArgs]) time.Duration { return 5 * time.Minute }

func (s *Store) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &purgeWorker{store: s})
}

func (s *Store) PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(
		river.PeriodicInterval(purgeInterval),
		func() (river.JobArgs, *river.InsertOpts) { return PurgeArgs{}, nil },
		&river.PeriodicJobOpts{ID: "viewerkey.purge", RunOnStart: true},
	)}
}
