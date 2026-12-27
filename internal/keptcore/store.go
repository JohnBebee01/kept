package keptcore

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type Store struct {
	BaseDir string
}

func NewStore(baseDir string) *Store {
	return &Store{BaseDir: baseDir}
}

func (s *Store) ConfigPath() string    { return filepath.Join(s.BaseDir, "config.json") }
func (s *Store) BookmarksPath() string { return filepath.Join(s.BaseDir, "bookmarks.json") }
func (s *Store) MetadataPath() string  { return filepath.Join(s.BaseDir, "metadata.json") }

func (s *Store) EnsureDir() error {
	return os.MkdirAll(s.BaseDir, 0o700)
}

func (s *Store) LoadConfig() (SyncConfig, error) {
	cfg := DefaultSyncConfig()
	data, err := os.ReadFile(s.ConfigPath())
	if os.IsNotExist(err) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("解析 config.json 失败：%w", err)
	}
	if cfg.WebDAVProtocol == "" {
		cfg.WebDAVProtocol = "https"
	}
	if cfg.GistFileName == "" {
		cfg.GistFileName = "bookmarks"
	}
	if cfg.HiddenHosts == nil {
		cfg.HiddenHosts = []string{}
	}
	return cfg, nil
}

func (s *Store) SaveConfig(cfg SyncConfig) error {
	if err := s.EnsureDir(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(s.ConfigPath(), append(data, '\n'), 0o600)
}

func (s *Store) ImportConfigFile(path string) (SyncConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return SyncConfig{}, err
	}
	cfg := DefaultSyncConfig()
	if err := json.Unmarshal(data, &cfg); err != nil {
		return SyncConfig{}, fmt.Errorf("配置文件格式错误：%w", err)
	}
	if err := s.SaveConfig(cfg); err != nil {
		return SyncConfig{}, err
	}
	return cfg, nil
}

func (s *Store) LoadBookmarks() ([]SyncNode, error) {
	data, err := os.ReadFile(s.BookmarksPath())
	if os.IsNotExist(err) {
		return []SyncNode{}, nil
	}
	if err != nil {
		return nil, err
	}
	var payload BookmarkPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("解析 bookmarks.json 失败：%w", err)
	}
	EnsureNodeIDs(payload.Bookmarks)
	return payload.Bookmarks, nil
}

func (s *Store) SaveBookmarks(nodes []SyncNode) error {
	if err := s.EnsureDir(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(NewBookmarkPayload(nodes), "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(s.BookmarksPath(), append(data, '\n'), 0o600)
}

func (s *Store) LoadMetadata() (LocalMetadata, error) {
	meta := DefaultMetadata()
	data, err := os.ReadFile(s.MetadataPath())
	if os.IsNotExist(err) {
		return meta, nil
	}
	if err != nil {
		return meta, err
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		return meta, fmt.Errorf("解析 metadata.json 失败：%w", err)
	}
	if meta.Notes == nil {
		meta.Notes = map[string]string{}
	}
	if meta.AddedAt == nil {
		meta.AddedAt = map[string]time.Time{}
	}
	if meta.Appearance == "" {
		meta.Appearance = "system"
	}
	if meta.GlobalShortcut == "" {
		meta.GlobalShortcut = "mod+shift+b"
	}
	if meta.SidebarWidth <= 0 {
		meta.SidebarWidth = 232
	}
	if meta.ListWidth <= 0 {
		meta.ListWidth = 308
	}
	// Preserve ShowFavicons=true when upgrading from older metadata.json without that key.
	if !meta.ShowFavicons && !bytesContainsKey(data, `"showFavicons"`) {
		meta.ShowFavicons = true
	}
	return meta, nil
}

func (s *Store) SaveMetadata(meta LocalMetadata) error {
	if err := s.EnsureDir(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(s.MetadataPath(), append(data, '\n'), 0o600)
}

func bytesContainsKey(data []byte, key string) bool {
	return bytes.Contains(data, []byte(key))
}

func writeFileAtomic(target string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(target)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, target); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}
