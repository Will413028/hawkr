package main

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/Will413028/hawkr/backend/internal/platform/idcolumns"
)

func main() {
	if err := run("."); err != nil {
		slog.New(slog.NewTextHandler(os.Stderr, nil)).Error("產生 sqlc overrides 失敗", slog.Any("error", err))
		os.Exit(1)
	}
}

func run(root string) error {
	dirs, err := idcolumns.ConfigDirs(root)
	if err != nil {
		return err
	}
	if len(dirs) == 0 {
		return errors.New("sqlc-overrides：找不到 sqlc.yaml，要在 backend/ 執行")
	}
	for _, dir := range dirs {
		current, want, err := idcolumns.Generate(dir)
		if err != nil {
			return err
		}
		if bytes.Equal(current, want) {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, "sqlc.yaml"), want, 0o600); err != nil {
			return err
		}
	}
	return nil
}
