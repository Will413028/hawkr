package handler

import (
	"encoding/json"
	"fmt"
	"strconv"
)

type FlexibleString string

func (fs *FlexibleString) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		*fs = FlexibleString(s)
		return nil
	}

	var f float64
	if err := json.Unmarshal(data, &f); err == nil {
		*fs = FlexibleString(strconv.FormatInt(int64(f), 10))
		return nil
	}

	return fmt.Errorf("amount must be a string or number, got: %s", string(data))
}

func (fs FlexibleString) String() string {
	return string(fs)
}

func (fs FlexibleString) MarshalJSON() ([]byte, error) {
	return json.Marshal(string(fs))
}
