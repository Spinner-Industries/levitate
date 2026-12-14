package handlers

import (
	"encoding/json"
	"net/http"
)

type AppConfig struct {
	MinSupportedVersion string         `json:"min_supported_version"`
	LatestVersion       string         `json:"latest_version"`
	AppStoreURL         string         `json:"app_store_url"`
	Flags               map[string]any `json:"flags"`
}

type AppConfigHandler struct{ config AppConfig }

func NewAppConfigHandler(config AppConfig) *AppConfigHandler {
	config.Flags = map[string]any{}
	return &AppConfigHandler{config: config}
}

func (h *AppConfigHandler) Get(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "max-age=60")
	json.NewEncoder(w).Encode(h.config)
}
