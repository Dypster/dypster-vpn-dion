// SPDX-License-Identifier: GPL-3.0-only
package main

// Отметка на сервере Dypster (как в Android): онлайн, имя устройства, срок ключа,
// объявление, номер новой версии для Windows. Только для ключей csqtt://.

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"time"
)

const helloURL = "https://control.dypster.ru/dvpn/api/hello"

type helloInfo struct {
	OK          bool     `json:"ok"`
	Exit        string   `json:"exit"`
	Expires     int64    `json:"expires"`
	Announce    string   `json:"announce"`
	Limit       bool     `json:"limit_exceeded"`
	WinVersion  string   `json:"win_version"`
	WinURL      string   `json:"win_url"`
	Rooms       []string `json:"rooms"`
}

func sendHello(ctx context.Context, st *Store) (*helloInfo, error) {
	st.Lock()
	k, ok := st.selectedKey()
	set := st.Settings
	st.Unlock()
	if !ok || k.Kind != "csqtt" {
		return nil, nil
	}
	c, err := parseCSQTT(k.Link)
	if err != nil {
		return nil, err
	}
	name := set.DeviceName
	if name == "" {
		name, _ = os.Hostname()
	}
	body, _ := json.Marshal(map[string]string{"k": keyHash(c.Password), "d": set.DeviceID, "n": name, "m": "Windows", "v": "win-" + appVersion})
	req, _ := http.NewRequestWithContext(ctx, "POST", helloURL, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{Proxy: nil}}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var h helloInfo
	if err := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 65536)).Decode(&h); err != nil || !h.OK {
		return nil, err
	}
	return &h, nil
}
