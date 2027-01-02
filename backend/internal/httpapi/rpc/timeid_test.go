package rpc_test

import (
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestTimeIDKey(t *testing.T) {
	t.Parallel()
	at := time.Date(2027, 1, 2, 3, 4, 5, 6, time.UTC)
	want := idfixture.Account(7)
	key := rpc.EncodeTimeIDKey(at, want.UUID())
	gotAt, got, err := rpc.DecodeTimeIDKey[ids.AccountID](key)
	if err != nil || !gotAt.Equal(at) || got != want {
		t.Fatalf("解回 %v %v %v", gotAt, got, err)
	}
	for name, bad := range map[string][]byte{
		"空的":    nil,
		"少一碼":   key[:len(key)-1],
		"多一碼":   append(append([]byte{}, key...), 0),
		"全零 ID": rpc.EncodeTimeIDKey(at, uuid.Nil()),
	} {
		if _, _, err := rpc.DecodeTimeIDKey[ids.AccountID](bad); err == nil {
			t.Errorf("%s：要被拒絕", name)
		}
	}
}
