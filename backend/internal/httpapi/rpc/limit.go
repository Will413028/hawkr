package rpc

import "time"

type Limit struct {
	Key    string
	Quota  int
	Window time.Duration
}

type Limiter interface {
	Allow(limits ...Limit) (ok bool, wait time.Duration)
}
