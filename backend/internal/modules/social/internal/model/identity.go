package model

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"uuid"
)

func ContentIdentity(body string, imageIDs ...uuid.UUID) string {
	ids := slices.Clone(imageIDs)
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return a.Compare(b) })
	encoded, err := json.Marshal(struct {
		Body   string
		Images []uuid.UUID
	}{body, append([]uuid.UUID{}, slices.Compact(ids)...)})
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

func ImageIDs(id *uuid.UUID) []uuid.UUID {
	if id == nil {
		return nil
	}
	return []uuid.UUID{*id}
}
