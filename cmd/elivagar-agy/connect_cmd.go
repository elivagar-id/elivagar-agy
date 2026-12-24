package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"agy-byom/internal/antigravity"
	"agy-byom/internal/config"
)

type connectStartResp struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
}

type connectPollResp struct {
	OK     bool   `json:"ok"`
	Status string `json:"status"`
	Error  string `json:"error"`
	User   struct {
		Email       string `json:"email"`
		DisplayName string `json:"display_name"`
	} `json:"user"`
	Provider struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Models int    `json:"models"`
	} `json:"provider"`
	Synced     bool   `json:"synced"`
	SyncError  string `json:"syncError"`
	Restarting bool   `json:"restarting"`
}

// cmdConnect logs the connector into an Élivagar account using the browser: the user
// approves a short code on elivagar.id and the local gateway receives a scoped API key.
func cmdConnect(args []string) error {
	fs := flag.NewFlagSet("connect", flag.ContinueOnError)
	noBrowser := fs.Bool("no-browser", false, "Do not open the browser automatically; print the URL instead")
	jsonOut := fs.Bool("json", false, "Emit JSON output")
	if err := fs.Parse(args); err != nil {
		return err
	}

	store, err := config.NewStore("")
	base := "http://127.0.0.1:24180"
	if err == nil {
		base = antigravity.EndpointBase(store.Get())
	}
	client := &http.Client{Timeout: 30 * time.Second}

	startBody, _ := json.Marshal(map[string]any{})
	resp, err := postLocalJSON(client, base+"/api/v1/elivagar/device/start", startBody)
	if err != nil {
		return fmt.Errorf("local gateway is not running at %s — run `elivagar-agy serve` first: %w", base, err)
	}
	var start connectStartResp
	if err := json.Unmarshal(resp, &start); err != nil || strings.TrimSpace(start.DeviceCode) == "" {
		return fmt.Errorf("could not start Élivagar login: %s", strings.TrimSpace(string(resp)))
	}

	if !*jsonOut {
		fmt.Println("Menghubungkan Elivagar AGY ke akun Élivagar…")
		fmt.Println()
		fmt.Printf("  1. Buka browser: %s\n", start.VerificationURI)
		fmt.Printf("  2. Pastikan kodenya sama: %s\n", start.UserCode)
		fmt.Println("  3. Klik “Hubungkan perangkat” di halaman yang terbuka.")
		fmt.Println()
		fmt.Println("Menunggu persetujuan… (kode berlaku 10 menit)")
	}
	if !*noBrowser {
		openBrowser(start.VerificationURI)
	}

	interval := time.Duration(start.Interval) * time.Second
	if interval < 2*time.Second {
		interval = 5 * time.Second
	}
	expiresIn := start.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 600
	}
	deadline := time.Now().Add(time.Duration(expiresIn) * time.Second)

	for {
		if time.Now().After(deadline) {
			return errors.New("kode sudah kedaluwarsa — jalankan `elivagar-agy connect` lagi")
		}
		payload, _ := json.Marshal(map[string]string{"device_code": start.DeviceCode})
		body, err := postLocalJSON(client, base+"/api/v1/elivagar/device/poll", payload)
		if err != nil {
			return fmt.Errorf("local gateway connection lost: %w", err)
		}
		var poll connectPollResp
		if err := json.Unmarshal(body, &poll); err != nil {
			return fmt.Errorf("unexpected gateway response: %s", string(body))
		}
		if !poll.OK && poll.Error != "" {
			return errors.New(poll.Error)
		}
		if poll.Status == "approved" {
			if *jsonOut {
				b, _ := json.MarshalIndent(poll, "", "  ")
				fmt.Println(string(b))
				return nil
			}
			fmt.Println()
			if poll.User.Email != "" {
				fmt.Printf("✓ Terhubung sebagai %s\n", poll.User.Email)
			} else {
				fmt.Println("✓ Terhubung ke akun Élivagar")
			}
			if poll.Provider.Models > 0 {
				fmt.Printf("✓ %d model Elivagar ditambahkan ke Antigravity\n", poll.Provider.Models)
			}
			if !poll.Synced && poll.SyncError != "" {
				fmt.Printf("! Model tersimpan, tapi sinkronisasi Antigravity gagal: %s\n", poll.SyncError)
				fmt.Println("  Jalankan `elivagar-agy fix` lalu buka ulang Antigravity.")
			} else if poll.Restarting {
				fmt.Println("Antigravity dimuat ulang otomatis — model langsung muncul setelah jendelanya terbuka lagi.")
			} else {
				fmt.Println("Selesai. Buka/tutup ulang Antigravity kalau model belum muncul.")
			}
			return nil
		}
		time.Sleep(interval)
	}
}

func postLocalJSON(client *http.Client, endpoint string, body []byte) ([]byte, error) {
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	payload, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return payload, fmt.Errorf("%s", strings.TrimSpace(string(payload)))
	}
	return payload, nil
}

// openBrowser opens a URL with the platform default browser without blocking.
func openBrowser(target string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", target)
	case "darwin":
		cmd = exec.Command("open", target)
	default:
		cmd = exec.Command("xdg-open", target)
	}
	_ = cmd.Start()
}
