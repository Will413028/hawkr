package main

import (
	"bytes"
	"encoding/json"
	"fmt"
)

type Config struct {
	SourceLocale string   `json:"sourceLocale"`
	Locales      []string `json:"locales"`
	Required     []string `json:"required"`
}

type ParamSpec struct {
	Enum string `json:"enum,omitempty"`
	Noun string `json:"noun,omitempty"`
	Type string `json:"type,omitempty"`
}

type Entry struct {
	Message             string               `json:"message"`
	Params              map[string]ParamSpec `json:"params,omitempty"`
	Description         string               `json:"description,omitempty"`
	DescriptionOverride string               `json:"descriptionOverride,omitempty"`
	Note                string               `json:"note,omitempty"`
}

type VariantDecl struct {
	Omit                map[string][]string `json:"omit,omitempty"`
	Description         string              `json:"description,omitempty"`
	DescriptionOverride string              `json:"descriptionOverride,omitempty"`
	Note                string              `json:"note,omitempty"`
}

type File struct {
	Default  map[string]Entry       `json:"default,omitempty"`
	Staff    map[string]Entry       `json:"staff,omitempty"`
	Reasons  map[string]Entry       `json:"reasons,omitempty"`
	Variants map[string]VariantDecl `json:"variants,omitempty"`
}

func decodeStrict(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if dec.More() {
		return fmt.Errorf("JSON 之後還有內容")
	}
	return nil
}

func ParseFile(data []byte) (*File, error) {
	var f File
	if err := decodeStrict(data, &f); err != nil {
		return nil, err
	}
	return &f, nil
}

func ParseConfig(data []byte) (*Config, error) {
	var c Config
	if err := decodeStrict(data, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

func MarshalFile(f *File) ([]byte, error) {
	return marshalJSON(f)
}

func marshalJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
