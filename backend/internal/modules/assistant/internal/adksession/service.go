package adksession

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"google.golang.org/adk/v2/platform"
	"google.golang.org/adk/v2/session"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type Service struct {
	db    *db.DB
	q     *queries
	guard Guard
}

type Guard func(ctx context.Context, userID string) error

var _ session.Service = (*Service)(nil)

func New(d *db.DB, guard Guard) *Service {
	return &Service{db: d, q: newQueries(d.Conn), guard: guard}
}

var ErrInOuterTx = errors.New("adksession：寫入不能開在外層 transaction 內")

var ErrEventExists = errors.New("adksession：event 已存在")

func requireNoOuterTx(ctx context.Context) error {
	if _, ok := db.TxFrom(ctx); ok {
		return ErrInOuterTx
	}
	return nil
}

func clampEvents(n int) int32 {
	if n > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(n) //nolint:gosec // 上面已夾到 MaxInt32；n 是 event 數量，不會是負數
}

func marshalState(m map[string]any) ([]byte, error) {
	if m == nil {
		m = map[string]any{}
	}
	return json.Marshal(m)
}

func unmarshalState(b []byte) (map[string]any, error) {
	m := map[string]any{}
	if len(b) == 0 {
		return m, nil
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("解 state JSON：%w", err)
	}
	return m, nil
}

func (s *Service) Create(ctx context.Context, req *session.CreateRequest) (*session.CreateResponse, error) {
	if req.AppName == "" || req.UserID == "" {
		return nil, fmt.Errorf("app_name and user_id are required, got app_name: %q, user_id: %q", req.AppName, req.UserID)
	}
	if err := requireNoOuterTx(ctx); err != nil {
		return nil, err
	}
	id := req.SessionID
	if id == "" {
		id = platform.NewUUID(ctx)
	}
	now := platform.Now(ctx).Truncate(time.Microsecond)
	appDelta, userDelta, sessDelta := splitDelta(req.State)
	sessJSON, err := marshalState(sessDelta)
	if err != nil {
		return nil, fmt.Errorf("編碼 session state：%w", err)
	}
	appJSON, err := marshalState(appDelta)
	if err != nil {
		return nil, fmt.Errorf("編碼 app state：%w", err)
	}
	userJSON, err := marshalState(userDelta)
	if err != nil {
		return nil, fmt.Errorf("編碼 user state：%w", err)
	}

	var out *liveSession
	err = s.db.InTx(ctx, func(ctx context.Context) error {
		q := s.q
		if err := s.guard(ctx, req.UserID); err != nil {
			return fmt.Errorf("確認使用者可建立 session：%w", err)
		}
		n, err := q.InsertSession(ctx, req.AppName, req.UserID, id, sessJSON, now)
		if err != nil {
			return fmt.Errorf("寫入 session：%w", err)
		}
		if n == 0 {
			return fmt.Errorf("session %q already exists", id)
		}
		if len(appDelta) > 0 {
			if err := q.MergeAppState(ctx, req.AppName, appJSON, now); err != nil {
				return fmt.Errorf("寫入 app state：%w", err)
			}
		}
		if len(userDelta) > 0 {
			if err := q.MergeUserState(ctx, req.AppName, req.UserID, userJSON, now); err != nil {
				return fmt.Errorf("寫入 user state：%w", err)
			}
		}
		row, err := q.GetSession(ctx, req.AppName, req.UserID, id)
		if err != nil {
			return fmt.Errorf("讀回 session：%w", err)
		}
		out, err = toLive(row.AppName, row.UserID, row.ID, row.State, row.AppState, row.UserState, row.UpdatedAt)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &session.CreateResponse{Session: out}, nil
}

func toLive(appName, userID, id string, sess, app, user []byte, updatedAt time.Time) (*liveSession, error) {
	sm, err := unmarshalState(sess)
	if err != nil {
		return nil, err
	}
	am, err := unmarshalState(app)
	if err != nil {
		return nil, err
	}
	um, err := unmarshalState(user)
	if err != nil {
		return nil, err
	}
	return &liveSession{appName: appName, userID: userID, sessionID: id, state: mergeStates(am, um, sm), updatedAt: updatedAt}, nil
}

func (s *Service) Get(ctx context.Context, req *session.GetRequest) (*session.GetResponse, error) {
	if req.AppName == "" || req.UserID == "" || req.SessionID == "" {
		return nil, fmt.Errorf("app_name, user_id, session_id are required, got app_name: %q, user_id: %q, session_id: %q", req.AppName, req.UserID, req.SessionID)
	}
	var live *liveSession
	err := s.db.InReadSnapshot(ctx, func(ctx context.Context) error {
		var err error
		live, err = s.getInSnapshot(ctx, req)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &session.GetResponse{Session: live}, nil
}

func (s *Service) getInSnapshot(ctx context.Context, req *session.GetRequest) (*liveSession, error) {
	q := s.q
	row, err := q.GetSession(ctx, req.AppName, req.UserID, req.SessionID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: %q", session.ErrNotFound, req.SessionID)
		}
		return nil, fmt.Errorf("讀 session：%w", err)
	}
	live, err := toLive(row.AppName, row.UserID, row.ID, row.State, row.AppState, row.UserState, row.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if req.ExcludeEvents {
		live.events = []*session.Event{}
		return live, nil
	}
	var after *time.Time
	if !req.After.IsZero() {
		a := req.After
		after = &a
	}
	var maxEvents *int32
	if req.NumRecentEvents > 0 {
		n := clampEvents(req.NumRecentEvents)
		maxEvents = &n
	}
	rows, err := q.ListEvents(ctx, req.AppName, req.UserID, req.SessionID, after, maxEvents)
	if err != nil {
		return nil, fmt.Errorf("讀 events：%w", err)
	}
	live.events = make([]*session.Event, 0, len(rows))
	for _, r := range slices.Backward(rows) {
		var ev session.Event
		if err := json.Unmarshal(r.Event, &ev); err != nil {
			return nil, fmt.Errorf("解 event %q：%w", r.ID, err)
		}
		live.events = append(live.events, &ev)
	}
	return live, nil
}

func (s *Service) List(ctx context.Context, req *session.ListRequest) (*session.ListResponse, error) {
	if req.AppName == "" {
		return nil, fmt.Errorf("app_name is required, got app_name: %q", req.AppName)
	}
	rows, err := s.q.ListSessions(ctx, req.AppName, req.UserID)
	if err != nil {
		return nil, fmt.Errorf("列 sessions：%w", err)
	}
	out := make([]session.Session, 0, len(rows))
	for _, r := range rows {
		live, err := toLive(r.AppName, r.UserID, r.ID, r.State, r.AppState, r.UserState, r.UpdatedAt)
		if err != nil {
			return nil, err
		}
		out = append(out, live)
	}
	return &session.ListResponse{Sessions: out}, nil
}

func (s *Service) Delete(ctx context.Context, req *session.DeleteRequest) error {
	if req.AppName == "" || req.UserID == "" || req.SessionID == "" {
		return fmt.Errorf("app_name, user_id, session_id are required, got app_name: %q, user_id: %q, session_id: %q", req.AppName, req.UserID, req.SessionID)
	}
	if err := s.q.DeleteSession(ctx, req.AppName, req.UserID, req.SessionID); err != nil {
		return fmt.Errorf("刪 session：%w", err)
	}
	return nil
}

func (s *Service) AppendEvent(ctx context.Context, cur session.Session, ev *session.Event) error {
	if cur == nil {
		return fmt.Errorf("session is nil")
	}
	if ev == nil {
		return fmt.Errorf("event is nil")
	}
	if ev.Partial {
		return nil
	}
	if err := requireNoOuterTx(ctx); err != nil {
		return err
	}
	if ev.ID == "" {
		ev.ID = platform.NewUUID(ctx)
	}
	ev.Timestamp = ev.Timestamp.Truncate(time.Microsecond)

	enc, err := encodeAppend(ev)
	if err != nil {
		return err
	}

	appName, userID, id := cur.AppName(), cur.UserID(), cur.ID()
	err = s.db.InTx(ctx, func(ctx context.Context) error {
		q := s.q
		if err := s.guard(ctx, userID); err != nil {
			return fmt.Errorf("確認使用者可寫入 session：%w", err)
		}
		if _, err := q.TouchSessionForAppend(ctx, appName, userID, id, enc.sessJSON, ev.Timestamp); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: %q, cannot apply event", session.ErrNotFound, id)
			}
			return fmt.Errorf("更新 session：%w", err)
		}
		n, err := q.InsertEvent(ctx, appName, userID, id, ev.ID, ev.Timestamp, enc.eventJSON)
		if err != nil {
			return fmt.Errorf("寫入 event：%w", err)
		}
		if n == 0 {
			return fmt.Errorf("%w: event %q in session %q", ErrEventExists, ev.ID, id)
		}
		if enc.hasApp {
			if err := q.MergeAppState(ctx, appName, enc.appJSON, ev.Timestamp); err != nil {
				return fmt.Errorf("寫入 app state：%w", err)
			}
		}
		if enc.hasUser {
			if err := q.MergeUserState(ctx, appName, userID, enc.userJSON, ev.Timestamp); err != nil {
				return fmt.Errorf("寫入 user state：%w", err)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if live, ok := cur.(*liveSession); ok {
		live.applyAppended(ev.Actions.StateDelta, enc.stored, ev.Timestamp)
	}
	return nil
}

type appendEncoding struct {
	stored    *session.Event
	eventJSON []byte
	sessJSON  []byte
	appJSON   []byte
	userJSON  []byte
	hasApp    bool
	hasUser   bool
}

func encodeAppend(ev *session.Event) (*appendEncoding, error) {
	stored := withoutTempKeys(ev)
	appDelta, userDelta, sessDelta := splitDelta(stored.Actions.StateDelta)
	enc := &appendEncoding{stored: stored, hasApp: len(appDelta) > 0, hasUser: len(userDelta) > 0}
	var err error
	if enc.eventJSON, err = json.Marshal(stored); err != nil {
		return nil, fmt.Errorf("編碼 event：%w", err)
	}
	if enc.sessJSON, err = marshalState(sessDelta); err != nil {
		return nil, fmt.Errorf("編碼 session state：%w", err)
	}
	if enc.appJSON, err = marshalState(appDelta); err != nil {
		return nil, fmt.Errorf("編碼 app state：%w", err)
	}
	if enc.userJSON, err = marshalState(userDelta); err != nil {
		return nil, fmt.Errorf("編碼 user state：%w", err)
	}
	return enc, nil
}
