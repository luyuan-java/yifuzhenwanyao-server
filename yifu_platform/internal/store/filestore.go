package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/luyuan-java/yifuzhenwanyao-server/yifu_platform/internal/domain"
)

// PersistedState 保存平台服需要跨进程重启留存的账号、订单账本、结算幂等表与转化漏斗统计。
// shortcut: single-file atomic JSON store, upgrade to PostgreSQL/MySQL when scaling past 1 platform node.
type PersistedState struct {
	Seq               int64                            `json:"seq"`
	Players           map[string]*domain.PlayerProfile `json:"players"`
	SettledMatch      map[string]bool                  `json:"settledMatch"`
	Orders            []domain.OrderRecord             `json:"orders"`
	ProcessedReceipts map[string]string                `json:"processedReceipts"` // receiptId -> orderId
	AnalyticsCounts   map[string]int                   `json:"analyticsCounts"`
}

type FileStore struct {
	path string
}

func NewFileStore(path string) *FileStore {
	return &FileStore{path: path}
}

func (f *FileStore) Enabled() bool {
	return f != nil && f.path != ""
}

func (f *FileStore) Load() (*PersistedState, error) {
	if !f.Enabled() {
		return nil, nil
	}
	raw, err := os.ReadFile(f.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var st PersistedState
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, err
	}
	return &st, nil
}

func (f *FileStore) Save(st PersistedState) error {
	if !f.Enabled() {
		return nil
	}
	dir := filepath.Dir(f.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := f.path + ".tmp"
	file, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := file.Write(raw); err != nil {
		_ = file.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, f.path); err != nil {
		// Windows 上目标文件已存在时兜底覆盖
		_ = os.Remove(f.path)
		if err2 := os.Rename(tmpPath, f.path); err2 != nil {
			_ = os.Remove(tmpPath)
			return err2
		}
	}
	return nil
}
