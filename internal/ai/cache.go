package ai

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const maxCacheEntries = 5000

// CacheEntry stores a cached LLM classification result keyed by content hash + model.
type CacheEntry struct {
	Category   string    `json:"category"`
	Confidence float64   `json:"confidence"`
	Reason     string    `json:"reason,omitempty"`
	Model      string    `json:"model"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// Cache is a pure-Go atomic JSON classification cache keyed by SHA-256 + model.
type Cache struct {
	mu      sync.RWMutex
	path    string
	dirty   bool
	entries map[string]CacheEntry
}

// NewCache loads or initializes a cache file at ~/.organice/ai_cache.json.
func NewCache() (*Cache, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return NewCacheAt(filepath.Join(home, ".organice", "ai_cache.json"))
}

// NewCacheAt loads or initializes a cache file at path.
func NewCacheAt(path string) (*Cache, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	c := &Cache{
		path:    path,
		entries: make(map[string]CacheEntry),
	}
	if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
		_ = json.Unmarshal(data, &c.entries)
		if c.entries == nil {
			c.entries = make(map[string]CacheEntry)
		}
	}
	return c, nil
}

func cacheKey(sha256Hex, model string) string {
	return model + "|" + sha256Hex
}

// Get returns a cached classification for (sha256Hex, model).
func (c *Cache) Get(sha256Hex, model string) (CacheEntry, bool) {
	if c == nil || sha256Hex == "" {
		return CacheEntry{}, false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	entry, ok := c.entries[cacheKey(sha256Hex, model)]
	return entry, ok
}

// Set stores a classification entry and marks the cache dirty.
func (c *Cache) Set(sha256Hex, model string, entry CacheEntry) {
	if c == nil || sha256Hex == "" {
		return
	}
	entry.Model = model
	entry.UpdatedAt = time.Now()

	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.entries) >= maxCacheEntries {
		// Evict oldest ~10% cheaply.
		removed := 0
		for k := range c.entries {
			delete(c.entries, k)
			removed++
			if removed >= maxCacheEntries/10 {
				break
			}
		}
	}
	c.entries[cacheKey(sha256Hex, model)] = entry
	c.dirty = true
}

// Save atomically persists the cache to disk if modified.
func (c *Cache) Save() error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	if !c.dirty {
		c.mu.Unlock()
		return nil
	}
	data, err := json.MarshalIndent(c.entries, "", "  ")
	if err != nil {
		c.mu.Unlock()
		return err
	}
	c.dirty = false
	path := c.path
	c.mu.Unlock()

	tmp, err := os.CreateTemp(filepath.Dir(path), ".ai-cache-tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}
