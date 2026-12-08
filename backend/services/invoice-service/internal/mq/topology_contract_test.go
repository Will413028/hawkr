package mq

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestSubscriptionMaxRetriesMatchesTopology(t *testing.T) {
	subs := Subscriptions(
		NewOrderPaidConsumer(nil, nil, nil, nil, nil, nil, nil),
		NewRefundFinalizedConsumer(nil, nil, nil, nil),
		NewOrderCancelledConsumer(nil, nil, nil, nil),
	)
	if len(subs) == 0 {
		t.Fatal("Subscriptions() 回空片段：這支測試會恆綠，先修 Subscriptions")
	}

	topology := loadTopologyRetries(t)
	if len(topology) == 0 {
		t.Fatal("topology.yaml 解析出 0 條 queue：解析器或路徑壞了，這支測試會恆綠")
	}

	checked := 0
	for _, sub := range subs {
		attempts, ok := topology[sub.Queue]
		if !ok {
			t.Errorf("queue %q 沒有登記在 infra/mq/topology/topology.yaml —— "+
				"passive declare 查不到 queue 不 crash、不進 DLQ，該訂閱會靜默失效", sub.Queue)
			continue
		}
		if sub.MaxRetries != attempts {
			t.Errorf("queue %q：Subscription.MaxRetries=%d 但 topology 的 retry.max_attempts=%d —— "+
				"兩者必須相同（58 §6.3.17）", sub.Queue, sub.MaxRetries, attempts)
		}
		checked++
	}
	if checked != len(subs) {
		t.Fatalf("只對拍了 %d/%d 條 subscription", checked, len(subs))
	}
}

func loadTopologyRetries(t *testing.T) map[string]int {
	t.Helper()
	path := filepath.Join("..", "..", "..", "..", "infra", "mq", "topology", "topology.yaml")
	f, err := os.Open(path) //nolint:gosec // 固定的 repo 內路徑
	if err != nil {
		t.Fatalf("開 topology.yaml（%s）：%v", path, err)
	}
	defer func() { _ = f.Close() }()

	out := map[string]int{}
	var currentQueue string
	inRetry := false
	inQueues := false

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case line == "queues:":
			inQueues = true
			continue
		case len(line) > 0 && line[0] != ' ' && line[0] != '-' && strings.HasSuffix(line, ":"):
			inQueues = false
			currentQueue, inRetry = "", false
			continue
		}
		if !inQueues {
			continue
		}

		if name, ok := strings.CutPrefix(line, "- name: "); ok {
			currentQueue = strings.TrimSpace(name)
			inRetry = false
			continue
		}
		if strings.TrimRight(line, " ") == "  retry:" {
			inRetry = true
			continue
		}
		if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   ") {
			inRetry = false
			continue
		}
		if inRetry && currentQueue != "" {
			if v, ok := strings.CutPrefix(strings.TrimSpace(line), "max_attempts:"); ok {
				n, err := strconv.Atoi(strings.TrimSpace(v))
				if err != nil {
					t.Fatalf("queue %s 的 max_attempts 解析失敗：%q", currentQueue, line)
				}
				out[currentQueue] = n
			}
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("讀 topology.yaml：%v", err)
	}
	return out
}

func TestTopologyParserFindsKnownQueues(t *testing.T) {
	got := loadTopologyRetries(t)
	for _, q := range []string{"invoice.order.paid", "invoice.order.refund.finalized", "invoice.order.cancelled"} {
		v, ok := got[q]
		if !ok {
			t.Fatalf("解析器沒認出 %q", q)
		}
		if v != ConsumerMaxRetries {
			t.Fatalf("%q 的 retry.max_attempts = %d，want %d", q, v, ConsumerMaxRetries)
		}
	}
	if v, ok := got["coupon.buyer.deleted"]; ok {
		t.Errorf("coupon.buyer.deleted 沒有 retry 區塊，解析器卻回了 %d", v)
	}
}
