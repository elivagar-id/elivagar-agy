package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"agy-byom/internal/antigravity"
	"agy-byom/internal/config"
	"agy-byom/internal/version"
)

const (
	elivagarPortalURL   = "https://elivagar.id"
	elivagarDeviceScope = "inference management:read"
)

// elivagarAPIBase is the Élivagar API origin used by the device login and the
// account monitor. Tests point ELIVAGAR_API_URL at a local stub.
func elivagarAPIBase() string {
	if raw := strings.TrimSpace(os.Getenv("ELIVAGAR_API_URL")); raw != "" {
		return strings.TrimRight(raw, "/")
	}
	return "https://api.elivagar.id"
}

func elivagarProvider(cfg config.Config) (config.ProviderConfig, bool) {
	for _, p := range cfg.Providers {
		if p.ID == "elivagar" {
			return p, true
		}
	}
	for _, p := range cfg.Providers {
		if strings.Contains(strings.ToLower(p.BaseURL), "elivagar.id") {
			return p, true
		}
	}
	return config.ProviderConfig{}, false
}

func elivagarDefaultName() string {
	host, err := os.Hostname()
	if err != nil || strings.TrimSpace(host) == "" {
		host = "Computer"
	}
	if len(host) > 40 {
		host = host[:40]
	}
	return host + " · Antigravity"
}

type elivagarDeviceStartReq struct {
	DeviceName string `json:"device_name,omitempty"`
	Platform   string `json:"platform,omitempty"`
	PortalURL  string `json:"portal_url,omitempty"`
}

type elivagarDeviceStartResp struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
}

type elivagarDeviceTokenResp struct {
	Status  string `json:"status"`
	APIKey  string `json:"api_key,omitempty"`
	KeyID   int64  `json:"key_id,omitempty"`
	KeyName string `json:"key_name,omitempty"`
	Prefix  string `json:"prefix,omitempty"`
	User    struct {
		ID          int64  `json:"id"`
		Email       string `json:"email"`
		DisplayName string `json:"display_name"`
	} `json:"user,omitempty"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func (s *Server) elivagarHTTPClient() *http.Client {
	if s.httpClient != nil {
		return s.httpClient
	}
	return &http.Client{Timeout: 20 * time.Second}
}

// handleElivagarDeviceStart asks Élivagar for a device code. The panel then opens the
// returned verification URI in the user's browser; nothing secret is involved yet.
func (s *Server) handleElivagarDeviceStart(w http.ResponseWriter, r *http.Request) {
	var req elivagarDeviceStartReq
	if r.Body != nil {
		_ = json.NewDecoder(io.LimitReader(r.Body, 8*1024)).Decode(&req)
	}
	if strings.TrimSpace(req.DeviceName) == "" {
		req.DeviceName = elivagarDefaultName()
	}
	if strings.TrimSpace(req.Platform) == "" {
		req.Platform = runtime.GOOS + "/" + runtime.GOARCH
	}
	if strings.TrimSpace(req.PortalURL) == "" {
		req.PortalURL = elivagarPortalURL
	}
	body, _ := json.Marshal(req)
	httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost,
		elivagarAPIBase()+"/v1/device/code", bytes.NewReader(body))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not build request"})
		return
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("User-Agent", "elivagar-agy/"+elivagarVersionForUA())
	resp, err := s.elivagarHTTPClient().Do(httpReq)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": "Élivagar is unreachable; check your connection and try again"})
		return
	}
	defer resp.Body.Close()
	payload, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": elivagarErrorMessage(payload, resp.StatusCode)})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload)
}

// handleElivagarDevicePoll polls Élivagar. When approved, the returned key never leaves
// the local gateway: it is written to the vault, the provider is configured, models are
// fetched and Antigravity is synced.
func (s *Server) handleElivagarDevicePoll(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DeviceCode string `json:"device_code"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 8*1024)).Decode(&req); err != nil || strings.TrimSpace(req.DeviceCode) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "device_code is required"})
		return
	}
	endpoint := elivagarAPIBase() + "/v1/device/token?device_code=" + url.QueryEscape(strings.TrimSpace(req.DeviceCode))
	httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodGet, endpoint, nil)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "could not build request"})
		return
	}
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("User-Agent", "elivagar-agy/"+elivagarVersionForUA())
	resp, err := s.elivagarHTTPClient().Do(httpReq)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": "Élivagar is unreachable; check your connection and try again"})
		return
	}
	defer resp.Body.Close()
	payload, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		writeJSON(w, resp.StatusCode, map[string]any{"ok": false, "error": elivagarErrorMessage(payload, resp.StatusCode)})
		return
	}
	var token elivagarDeviceTokenResp
	if err := json.Unmarshal(payload, &token); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": "unexpected response from Élivagar"})
		return
	}
	if token.Status != "approved" || token.APIKey == "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "status": token.Status})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	result, err := s.completeElivagarConnect(ctx, token)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	result["ok"] = true
	result["status"] = "approved"
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) completeElivagarConnect(ctx context.Context, token elivagarDeviceTokenResp) (map[string]any, error) {
	preset := config.ProviderPresets()["elivagar"]
	baseURL := preset.BaseURL
	if baseURL == "" {
		baseURL = elivagarAPIBase() + "/v1"
	}
	prov := config.ProviderConfig{
		ID:       "elivagar",
		Name:     "Elivagar",
		Enabled:  true,
		API:      "openai-compatible",
		BaseURL:  baseURL,
		AuthType: "bearer",
		APIKey:   config.NewSecret(token.APIKey),
		Source:   "manual",
	}
	cfg := s.store.Get()
	_, models, err := s.discoverProviderModels(ctx, cfg, prov)
	if err == nil && len(models) > 0 {
		converted := make([]config.ModelConfig, 0, len(models))
		for _, m := range models {
			if strings.TrimSpace(m.ID) == "" {
				continue
			}
			converted = append(converted, modelFromDiscovery(m))
		}
		prov.Models = converted
	}
	if len(prov.Models) == 0 {
		// Discovery failed or returned nothing: keep the preset defaults so the connector
		// is usable right away; the panel can refresh models once the network is back.
		prov.Models = preset.DefaultModels
	}

	replaced := false
	for i := range cfg.Providers {
		if cfg.Providers[i].ID == prov.ID {
			cfg.Providers[i] = prov
			replaced = true
			break
		}
	}
	if !replaced {
		cfg.Providers = append(cfg.Providers, prov)
	}
	if err := s.store.Save(cfg); err != nil {
		return nil, fmt.Errorf("could not save provider: %w", err)
	}

	synced := false
	syncError := ""
	if status, serr := antigravity.ApplySync(cfg); serr != nil {
		syncError = serr.Error()
	} else {
		synced = true
		_ = status
	}
	// Antigravity reads customModelsConfig and the shell environment only at startup, so the
	// freshly synced models stay invisible until it reloads. Give the HTTP response a moment
	// to reach the panel, then run the same graceful restart as `restart-antigravity --yes`.
	restarting := synced && scheduleAntigravityReload()
	return map[string]any{
		"provider": map[string]any{
			"id":     prov.ID,
			"name":   prov.Name,
			"models": len(prov.Models),
		},
		"user": map[string]any{
			"email":        token.User.Email,
			"display_name": token.User.DisplayName,
		},
		"synced":     synced,
		"syncError":  syncError,
		"restarting": restarting,
	}, nil
}

// prettyElivagarModelName keeps the Antigravity label readable when the API returns no
// display name. Antigravity's picker maps brand icons from readable family names, so raw
// slugs like `qwen4-35b-a3b-uncensored` would otherwise render iconless.
func prettyElivagarModelName(id string) string {
	switch strings.ToLower(strings.TrimSpace(id)) {
	case "elivagar":
		return "Elivagar"
	case "elivagar-flash":
		return "Elivagar Flash"
	case "deepseek-v4.1-flash-1017-fast":
		return "DeepSeek V4.1 Flash 1017 Fast"
	case "deepseek-v4.1-flash-1017":
		return "DeepSeek V4.1 Flash 1017"
	case "deepseek-v4.1-flash-1214-fast":
		return "DeepSeek V4.1 Flash 1214 Fast"
	case "deepseek-v4-1-flash-1214-dedicated":
		return "DeepSeek V4.1 Flash 1214 Dedicated"
	case "glm-5.3-flash-fast":
		return "GLM 5.3 Flash Fast"
	case "glm-5.3-flash":
		return "GLM 5.3 Flash"
	case "qwen4-35b-a3b-uncensored":
		return "Qwen 4 35B A3B Uncensored"
	case "muse-ember-1-1":
		return "Muse Ember 1.1"
	default:
		return id
	}
}

func modelFromDiscovery(m discoveredModel) config.ModelConfig {
	inputs := make([]string, 0, len(m.Inputs))
	for _, in := range m.Inputs {
		if strings.TrimSpace(in) != "" {
			inputs = append(inputs, in)
		}
	}
	if len(inputs) == 0 {
		inputs = []string{"text"}
	}
	reasoning := m.Reasoning != nil && *m.Reasoning
	tools := m.SupportsTools == nil || *m.SupportsTools
	name := strings.TrimSpace(m.Name)
	if name == "" {
		name = prettyElivagarModelName(m.ID)
	}
	maxOut := m.MaxTokens
	if maxOut <= 0 {
		maxOut = 32768
	}
	defaultOut := 16384
	if maxOut < defaultOut {
		defaultOut = maxOut
	}
	thinking := config.ThinkingConfig{}
	if reasoning {
		thinking = config.ThinkingConfig{Mode: "enabled", Efforts: []string{"low", "medium", "high"}, DefaultLevel: "high"}
	}
	return config.ModelConfig{
		ID:            m.ID,
		Alias:         m.ID,
		Name:          name,
		Enabled:       true,
		Inputs:        inputs,
		Reasoning:     reasoning,
		Thinking:      thinking,
		ContextWindow: m.ContextWindow,
		MaxTokens:     maxOut,
		DefaultMaxOut: defaultOut,
		SupportsTools: tools,
		Pricing:       m.Pricing,
	}
}

// handleElivagarAccount proxies read-only account data for the panel using the provider's
// API key. The key stays in the local vault and is never sent to the browser.
func (s *Server) handleElivagarAccount(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.Get()
	prov, ok := elivagarProvider(cfg)
	if !ok || strings.TrimSpace(prov.APIKey.Expose()) == "" {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"ok":      false,
			"error":   "not_connected",
			"message": "Connect an Élivagar account first",
		})
		return
	}
	key := strings.TrimSpace(prov.APIKey.Expose())
	apiRoot := elivagarRootFromBase(prov.BaseURL)
	client := s.elivagarHTTPClient()

	fetch := func(ctx context.Context, path string) (json.RawMessage, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiRoot+path, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "elivagar-agy/"+elivagarVersionForUA())
		resp, err := client.Do(req)
		if err != nil {
			return nil, errors.New("Élivagar is unreachable")
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, errors.New("unauthorized")
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("Élivagar returned HTTP %d", resp.StatusCode)
		}
		if !json.Valid(body) {
			return nil, errors.New("Élivagar returned an unexpected response")
		}
		return json.RawMessage(body), nil
	}

	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()

	// Sequential on purpose: five small reads on a local gateway are fast and this keeps
	// the error message tied to the endpoint that actually failed.
	me, err := fetch(ctx, "/v1/auth/me")
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	dashboard, err := fetch(ctx, "/v1/dashboard")
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	usage7, _ := fetch(ctx, "/v1/usage?days=7")
	usage30, _ := fetch(ctx, "/v1/usage?days=30")
	grants, _ := fetch(ctx, "/v1/packages/mine")
	devices, _ := fetch(ctx, "/v1/devices")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"user":      me,
		"dashboard": dashboard,
		"usage7":    usage7,
		"usage30":   usage30,
		"grants":    grants,
		"devices":   devices,
		"fetchedAt": time.Now().Unix(),
	})
}

// --- Live monitor + inline widget settings ------------------------------------------------

type elivagarLiveCache struct {
	mu            sync.Mutex
	at            time.Time
	balanceMicros *int64
	email         string
	err           string
}

var elivagarLiveState elivagarLiveCache

const elivagarLiveCacheTTL = 15 * time.Second

// handleElivagarLive powers the Account tab's live card and the optional inline widget.
// It is strictly scoped to the Élivagar provider: other providers' traffic never appears
// here, and account reads use the same Élivagar API key stored in the vault.
func (s *Server) handleElivagarLive(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.Get()
	prov, haveProvider := elivagarProvider(cfg)
	key := ""
	if haveProvider {
		key = strings.TrimSpace(prov.APIKey.Expose())
	}
	connected := haveProvider && key != ""
	out := map[string]any{
		"ok":           true,
		"scope":        "elivagar",
		"connected":    connected,
		"generated_at": time.Now().Unix(),
	}
	if !connected {
		out["state"] = "not_connected"
		writeJSON(w, http.StatusOK, out)
		return
	}

	// Only request events whose provider is the Élivagar provider count toward the live card.
	elivagarProviderIDs := map[string]bool{"elivagar": true}
	for _, p := range cfg.Providers {
		if p.ID == "elivagar" || strings.Contains(strings.ToLower(p.BaseURL), "elivagar.id") {
			elivagarProviderIDs[p.ID] = true
		}
	}
	summary := s.telemetry.Summary(30)
	var stats struct {
		requests, errors int64
		input, output    int64
		cacheRead        int64
		cacheCreate      int64
		costUSD          float64
		latencyMs        int64
		ttftMs           int64
		matched          int
	}
	for _, p := range summary.ByProvider {
		if !elivagarProviderIDs[p.ProviderID] {
			continue
		}
		stats.requests += p.Requests
		stats.errors += p.Errors
		stats.input += p.InputTokens
		stats.output += p.OutputTokens
		stats.cacheRead += p.CacheReadTokens
		stats.cacheCreate += p.CacheCreateTokens
		stats.costUSD += p.EstimatedCostUSD
		stats.latencyMs += p.AvgLatencyMs
		stats.ttftMs += p.AvgTTFTMs
		stats.matched++
	}
	avgLatency, avgTTFT := int64(0), int64(0)
	if stats.matched > 0 {
		avgLatency = stats.latencyMs / int64(stats.matched)
		avgTTFT = stats.ttftMs / int64(stats.matched)
	}
	cacheBase := stats.input + stats.cacheRead + stats.cacheCreate
	cacheHit := 0.0
	if cacheBase > 0 {
		cacheHit = float64(stats.cacheRead) / float64(cacheBase) * 100
	}
	lastElivagar := map[string]any(nil)
	for i := len(summary.RecentRequests) - 1; i >= 0; i-- {
		ev := summary.RecentRequests[i]
		if elivagarProviderIDs[ev.ProviderID] {
			lastElivagar = map[string]any{
				"model":         ev.ModelID,
				"model_ref":     ev.ModelRef,
				"provider":      ev.ProviderID,
				"at":            ev.Timestamp.Unix(),
				"status":        ev.StatusCode,
				"latency_ms":    ev.LatencyMs,
				"ttft_ms":       ev.TTFTMs,
				"input_tokens":  ev.InputTokens,
				"output_tokens": ev.OutputTokens,
				"cache_read":    ev.CacheReadTokens,
			}
			break
		}
	}
	lastProvider, lastModel := "", ""
	lastAt := int64(0)
	if n := len(summary.RecentRequests); n > 0 {
		ev := summary.RecentRequests[n-1]
		lastProvider, lastModel, lastAt = ev.ProviderID, ev.ModelID, ev.Timestamp.Unix()
	}
	out["stats"] = map[string]any{
		"requests":            stats.requests,
		"errors":              stats.errors,
		"input_tokens":        stats.input,
		"output_tokens":       stats.output,
		"cache_read_tokens":   stats.cacheRead,
		"cache_create_tokens": stats.cacheCreate,
		"cache_hit_pct":       cacheHit,
		"avg_latency_ms":      avgLatency,
		"avg_ttft_ms":         avgTTFT,
		"cost_usd":            stats.costUSD,
	}
	out["last"] = lastElivagar
	out["last_provider"] = lastProvider
	out["last_model"] = lastModel
	out["last_at"] = lastAt

	// Account balance (cached briefly; a dashboard poll is not needed every 3 seconds).
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	account := elivagarLiveAccountSnapshot(ctx, s.elivagarHTTPClient(), elivagarRootFromBase(prov.BaseURL), key)
	out["account"] = account
	if account["error"] != nil && account["error"] != "" {
		out["state"] = "account_error"
	} else {
		out["state"] = "live"
	}
	writeJSON(w, http.StatusOK, out)
}

func elivagarLiveAccountSnapshot(ctx context.Context, client *http.Client, apiRoot, key string) map[string]any {
	elivagarLiveState.mu.Lock()
	fresh := time.Since(elivagarLiveState.at) < elivagarLiveCacheTTL
	balance := elivagarLiveState.balanceMicros
	email := elivagarLiveState.email
	lastErr := elivagarLiveState.err
	elivagarLiveState.mu.Unlock()
	if fresh && (balance != nil || lastErr != "") {
		return liveAccountPayload(balance, email, lastErr)
	}
	fetch := func(path string) (json.RawMessage, int, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiRoot+path, nil)
		if err != nil {
			return nil, 0, err
		}
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "elivagar-agy/"+elivagarVersionForUA())
		resp, err := client.Do(req)
		if err != nil {
			return nil, 0, errors.New("Élivagar is unreachable")
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, resp.StatusCode, fmt.Errorf("Élivagar returned HTTP %d", resp.StatusCode)
		}
		return body, resp.StatusCode, nil
	}
	dashBody, status, err := fetch("/v1/dashboard")
	newErr := ""
	var newBalance *int64
	newEmail := email
	if err != nil {
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			newErr = "unauthorized"
		} else {
			newErr = "unreachable"
		}
	} else {
		var dash struct {
			BalanceMicros *int64 `json:"balance_micros"`
		}
		if json.Unmarshal(dashBody, &dash) == nil && dash.BalanceMicros != nil {
			newBalance = dash.BalanceMicros
		} else {
			newErr = "unexpected_response"
		}
	}
	if newErr == "" {
		if meBody, _, merr := fetch("/v1/auth/me"); merr == nil {
			var me struct {
				Email string `json:"email"`
			}
			if json.Unmarshal(meBody, &me) == nil && strings.TrimSpace(me.Email) != "" {
				newEmail = strings.TrimSpace(me.Email)
			}
		}
	}
	elivagarLiveState.mu.Lock()
	if newErr == "" && newBalance != nil {
		elivagarLiveState.balanceMicros = newBalance
		elivagarLiveState.email = newEmail
		elivagarLiveState.err = ""
		balance = newBalance
		email = newEmail
		lastErr = ""
	} else {
		elivagarLiveState.err = newErr
		if balance == nil {
			balance = nil
		}
		lastErr = newErr
	}
	elivagarLiveState.at = time.Now()
	elivagarLiveState.mu.Unlock()
	return liveAccountPayload(balance, email, lastErr)
}

func liveAccountPayload(balance *int64, email, errText string) map[string]any {
	payload := map[string]any{
		"balance_micros": balance,
		"email":          email,
	}
	if errText != "" {
		payload["error"] = errText
	} else {
		payload["error"] = nil
	}
	return payload
}

// handleElivagarIcons reads or toggles the embedded brand icons in the Antigravity
// model picker (iconDetails.uri on catalog entries). Enabled by default.
func (s *Server) handleElivagarIcons(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var body struct {
			Enabled bool `json:"enabled"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid body"})
			return
		}
		cfg := s.store.Get()
		cfg.Antigravity.DisableModelIcons = !body.Enabled
		if err := s.store.Save(cfg); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
	}
	cfg := s.store.Get()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"enabled": !cfg.Antigravity.DisableModelIcons,
	})
}

// handleElivagarInline reads or writes the opt-in inline widget preference. The widget
// itself is injected by the sidecar via the renderer debugging port; this endpoint only
// stores {enabled: bool}.
func (s *Server) handleElivagarInline(w http.ResponseWriter, r *http.Request) {
	dir, err := config.DefaultConfigDir()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	path := filepath.Join(dir, "inline-widget.json")
	read := func() bool {
		raw, err := os.ReadFile(path)
		if err != nil {
			return false
		}
		var v struct {
			Enabled bool `json:"enabled"`
		}
		return json.Unmarshal(raw, &v) == nil && v.Enabled
	}
	if r.Method == http.MethodPost {
		var body struct {
			Enabled bool `json:"enabled"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid body"})
			return
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		raw, _ := json.MarshalIndent(map[string]any{"enabled": body.Enabled}, "", "  ")
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
	}
	debugAvailable := false
	if profile := strings.TrimSpace(os.Getenv("ELIVAGAR_AGY_PROFILE")); profile != "" {
		_, err := os.Stat(filepath.Join(profile, "DevToolsActivePort"))
		debugAvailable = err == nil
	} else if cfgDir, cerr := os.UserConfigDir(); cerr == nil {
		_, err := os.Stat(filepath.Join(cfgDir, "Antigravity", "DevToolsActivePort"))
		debugAvailable = err == nil
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                   true,
		"enabled":              read(),
		"debug_port_available": debugAvailable,
	})
}

// handleElivagarDisconnect removes the local provider configuration without revoking the
// remote key (revocation lives in the Élivagar dashboard, where it can be audited).
func (s *Server) handleElivagarDisconnect(w http.ResponseWriter, r *http.Request) {
	cfg := s.store.Get()
	kept := make([]config.ProviderConfig, 0, len(cfg.Providers))
	removed := false
	for _, p := range cfg.Providers {
		if p.ID == "elivagar" {
			removed = true
			continue
		}
		kept = append(kept, p)
	}
	if removed {
		cfg.Providers = kept
		if err := s.store.Save(cfg); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		_, _ = antigravity.ApplySync(cfg)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"removed": removed,
		"message": "Disconnected locally. Revoke the device key in the Élivagar dashboard if you want it invalidated.",
	})
}

// scheduleAntigravityReload asks the installed CLI subcommand to quit and reopen Antigravity
// gracefully so the picker picks up the synced models. Best effort and non-blocking: a machine
// without Antigravity simply reports "not running".
func scheduleAntigravityReload() bool {
	if strings.TrimSpace(os.Getenv("ELIVAGAR_AGY_NO_RESTART")) == "1" {
		return false
	}
	exe, err := os.Executable()
	if err != nil || strings.TrimSpace(exe) == "" {
		return false
	}
	go func() {
		time.Sleep(1800 * time.Millisecond)
		cmd := exec.Command(exe, "restart-antigravity", "--yes")
		cmd.Stdin = nil
		cmd.Stdout = nil
		cmd.Stderr = nil
		_ = cmd.Start()
	}()
	return true
}

func elivagarRootFromBase(baseURL string) string {
	raw := strings.TrimSpace(baseURL)
	if raw == "" {
		raw = elivagarAPIBase() + "/v1"
	}
	u, err := url.Parse(raw)
	if err == nil && u.Scheme != "" && u.Host != "" {
		return u.Scheme + "://" + u.Host
	}
	return elivagarAPIBase()
}

func elivagarErrorMessage(payload []byte, status int) string {
	var envelope struct {
		Error struct {
			Message string `json:"message"`
			Code    string `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal(payload, &envelope) == nil && strings.TrimSpace(envelope.Error.Message) != "" {
		return envelope.Error.Message
	}
	return fmt.Sprintf("Élivagar returned HTTP %d", status)
}

// elivagarVersionForUA keeps the User-Agent honest without importing the version package
// into every helper above.
func elivagarVersionForUA() string {
	return strings.TrimSpace(version.Version)
}
