// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/prodject/vbridge/androidcore/boxlink"
)

type Key struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"` // csqtt | vless | hysteria2
	Link    string `json:"-"`
	Sealed  string `json:"sealed"` // ссылка, зашифрованная DPAPI (Windows)
	Host    string `json:"host"`
	Expires int64  `json:"expires,omitempty"`
}

type Settings struct {
	Mode        string `json:"mode"` // proxy | tun
	Autostart   bool   `json:"autostart"`
	AutoConnect bool   `json:"autoconnect"`
	Theme       string `json:"theme"` // auto | dark | light
	DeviceID    string `json:"device_id"`
	DeviceName  string `json:"device_name"`
}

type Store struct {
	mu       sync.Mutex
	path     string
	Keys     []Key    `json:"keys"`
	Selected string   `json:"selected"`
	Settings Settings `json:"settings"`
}

func dataDir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		base = "."
	}
	return filepath.Join(base, "Dypster VPN")
}

func openStore() *Store {
	s := &Store{path: filepath.Join(dataDir(), "state.json")}
	if data, err := os.ReadFile(s.path); err == nil {
		_ = json.Unmarshal(data, s)
	}
	for i := range s.Keys {
		if raw, err := unseal(s.Keys[i].Sealed); err == nil {
			s.Keys[i].Link = raw
		}
	}
	if s.Settings.Mode == "" {
		s.Settings.Mode = "proxy"
	}
	if s.Settings.Theme == "" {
		s.Settings.Theme = "auto"
	}
	if s.Settings.DeviceID == "" {
		b := make([]byte, 8)
		_, _ = rand.Read(b)
		s.Settings.DeviceID = "w" + hex.EncodeToString(b)
		_ = s.save()
	}
	return s
}

func (s *Store) save() error {
	_ = os.MkdirAll(filepath.Dir(s.path), 0o700)
	for i := range s.Keys {
		if s.Keys[i].Link != "" {
			if sealed, err := seal(s.Keys[i].Link); err == nil {
				s.Keys[i].Sealed = sealed
			}
		}
	}
	data, _ := json.MarshalIndent(s, "", " ")
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) Lock()   { s.mu.Lock() }
func (s *Store) Unlock() { s.mu.Unlock() }

func (s *Store) selectedKey() (Key, bool) {
	for _, k := range s.Keys {
		if k.ID == s.Selected {
			return k, true
		}
	}
	if len(s.Keys) > 0 {
		return s.Keys[0], true
	}
	return Key{}, false
}

// parseKey проверяет ссылку и возвращает описание ключа.
func parseKey(raw string) (Key, error) {
	raw = strings.TrimSpace(raw)
	k := Key{Link: raw}
	switch {
	case strings.HasPrefix(strings.ToLower(raw), "csqtt://"):
		c, err := parseCSQTT(raw)
		if err != nil {
			return k, err
		}
		k.Kind, k.Host, k.Expires, k.Name = "csqtt", c.Host, c.Expires, c.Name
		if k.Name == "" {
			k.Name = "Dypster"
		}
	case boxlink.IsLink(raw):
		out, err := boxlink.Outbound(raw)
		if err != nil {
			return k, err
		}
		k.Kind, k.Host = out["type"].(string), out["server"].(string)
		if i := strings.Index(raw, "#"); i >= 0 {
			k.Name, _ = urlUnescape(raw[i+1:])
		}
		if k.Name == "" {
			k.Name = map[string]string{"vless": "VLESS", "hysteria2": "Hysteria2"}[k.Kind]
		}
	default:
		return k, errors.New("Подходят ссылки csqtt://, vless:// и hysteria2://")
	}
	sum := sha256.Sum256([]byte(raw))
	k.ID = base64.RawURLEncoding.EncodeToString(sum[:9])
	return k, nil
}

func keyHash(password string) string {
	sum := sha256.Sum256([]byte(password))
	return hex.EncodeToString(sum[:])[:24]
}

var startedAt = time.Now()
