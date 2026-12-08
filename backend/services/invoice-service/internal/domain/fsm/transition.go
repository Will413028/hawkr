package fsm

import "fmt"

type TransitionKind int

const (
	TransitionRecord TransitionKind = iota

	TransitionSelfLoop
)

func CheckOperation(from, to string) (TransitionKind, error) {
	if from == to {
		return TransitionSelfLoop, nil
	}
	if !CanTransitionOperation(from, to) {
		return TransitionRecord, fmt.Errorf(
			"fsm: operation transition %s -> %s is not in the M2 table (I7)", from, to)
	}
	return TransitionRecord, nil
}

func CheckDocument(from, to string) (TransitionKind, error) {
	if from == to {
		return TransitionSelfLoop, nil
	}
	if !CanTransitionDocument(from, to) {
		return TransitionRecord, fmt.Errorf(
			"fsm: document transition %s -> %s is not in the M1 table (I7)", from, to)
	}
	return TransitionRecord, nil
}
