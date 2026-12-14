package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/gofrs/flock"

	"github.com/chaserensberger/wingman/mcp"
)

func UpdateMCP(name string, entry *mcp.ServerConfig) error {
	path, err := DefaultPath()
	if err != nil {
		return err
	}
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	} else if info, statErr := os.Lstat(path); !os.IsNotExist(err) || statErr == nil && info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("resolve config: %w", err)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	lock := flock.New(path + ".lock")
	if err := lock.Lock(); err != nil {
		return err
	}
	defer lock.Unlock()
	doc := map[string]json.RawMessage{}
	data, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(data, &doc); err != nil {
			return err
		}
		if doc == nil {
			return errors.New("wingman.json must contain an object")
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	var servers map[string]json.RawMessage
	if raw, ok := doc["mcp"]; ok {
		if err := json.Unmarshal(raw, &servers); err != nil {
			return err
		}
	}
	if servers == nil {
		servers = make(map[string]json.RawMessage)
	}
	_, exists := servers[name]
	if entry == nil {
		if !exists {
			return fmt.Errorf("MCP server %q is not configured", name)
		}
		delete(servers, name)
	} else {
		if exists {
			return fmt.Errorf("MCP server %q already exists", name)
		}
		servers[name], err = json.Marshal(entry)
		if err != nil {
			return err
		}
	}
	doc["mcp"], err = json.Marshal(servers)
	if err != nil {
		return err
	}
	content, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, ".wingman-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if _, err := temp.Write(append(content, '\n')); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if _, err := Load(temp.Name()); err != nil {
		return err
	}
	return os.Rename(temp.Name(), path)
}
