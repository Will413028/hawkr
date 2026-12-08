package run

import (
	"errors"
	"fmt"
	"slices"
	"sort"
)

const (
	StatusQueued          = "QUEUED"
	StatusRunning         = "RUNNING"
	StatusWaitingForInput = "WAITING_FOR_INPUT"
	StatusCancelRequested = "CANCEL_REQUESTED"
	StatusSucceeded       = "SUCCEEDED"
	StatusFailed          = "FAILED"
	StatusCancelled       = "CANCELLED"
)

var edges = map[string][]string{
	StatusQueued:          {StatusRunning, StatusCancelRequested, StatusFailed},
	StatusRunning:         {StatusWaitingForInput, StatusSucceeded, StatusFailed, StatusCancelRequested},
	StatusCancelRequested: {StatusCancelled, StatusFailed},
	StatusWaitingForInput: {StatusSucceeded, StatusCancelled},
	StatusSucceeded:       nil,
	StatusFailed:          nil,
	StatusCancelled:       nil,
}

func IsTerminal(status string) bool {
	out, known := edges[status]
	return known && len(out) == 0
}

func CanTransition(from, to string) bool {
	return slices.Contains(edges[from], to)
}

func allowedFrom(to string) []string {
	var out []string
	for from, tos := range edges {
		if slices.Contains(tos, to) {
			out = append(out, from)
		}
	}
	sort.Strings(out)
	return out
}

func publicFrom(to string) []string {
	from := allowedFrom(to)
	if to == StatusSucceeded {
		from = slices.DeleteFunc(from, func(s string) bool { return s == StatusWaitingForInput })
	}
	return from
}

func activeStatuses() []string {
	var out []string
	for status, tos := range edges {
		if len(tos) > 0 {
			out = append(out, status)
		}
	}
	sort.Strings(out)
	return out
}

var ErrRunTerminal = errors.New("run：已在終態")

type InvalidTransitionError struct {
	From, To string
}

func (e *InvalidTransitionError) Error() string {
	return fmt.Sprintf("run：不允許從 %s 轉到 %s", e.From, e.To)
}
