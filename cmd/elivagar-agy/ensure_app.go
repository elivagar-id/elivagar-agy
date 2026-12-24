package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	"agy-byom/internal/antigravity"
	"agy-byom/internal/config"
)

// cmdEnsureApp runs at logon after the startup launcher brings the gateway up.
//
// Antigravity can start before the gateway is listening; its first
// /v1internal:loadCodeAssist then fails and the window stays on "Error Loading
// Models" until the user restarts the app by hand. When the language server
// started BEFORE the gateway became ready and never fetched the catalog after
// the gateway came up, restart it once so the models appear without a manual
// step. A language server that starts after the gateway is ready is left alone.
func cmdEnsureApp(args []string) error {
	fs := flag.NewFlagSet("ensure-app", flag.ExitOnError)
	cfgPath := fs.String("config", "", "Path to config.json vault")
	waitSec := fs.Int("wait", 30, "Seconds to wait for the gateway to answer /healthz")
	graceSec := fs.Int("grace", 4, "Seconds to let an already-failed App retry before restarting it")
	quiet := fs.Bool("quiet", false, "Suppress progress output")
	_ = fs.Parse(args)

	store, err := config.NewStore(*cfgPath)
	if err != nil {
		return err
	}
	cfg := store.Get()
	expected := len(antigravity.BuildCustomModelsList(cfg))
	if expected == 0 {
		return nil
	}
	base := antigravity.EndpointBase(cfg)

	client := &http.Client{Timeout: 1500 * time.Millisecond}
	deadline := time.Now().Add(time.Duration(*waitSec) * time.Second)
	var readyAt time.Time
	for {
		resp, gerr := client.Get(base + "/healthz")
		if gerr == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				readyAt = time.Now()
				break
			}
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("gateway did not answer at %s", base)
		}
		time.Sleep(300 * time.Millisecond)
	}

	in := appInputFn(base, expected)
	if len(in.Procs) == 0 {
		return nil // Antigravity is not open yet; it will start against a ready gateway.
	}
	if evaluateApp(in, time.Now()).Status == appOK {
		return nil
	}
	// Only a language server that was already alive before the gateway became
	// ready could have failed loadCodeAssist. One that starts later is fine.
	raced := false
	for _, p := range in.Procs {
		if !p.Started.IsZero() && p.Started.Before(readyAt) {
			raced = true
			break
		}
	}
	if !raced {
		return nil
	}
	if *graceSec > 0 {
		time.Sleep(time.Duration(*graceSec) * time.Second)
	}
	if in = appInputFn(base, expected); len(in.Procs) == 0 || evaluateApp(in, time.Now()).Status == appOK {
		return nil
	}
	if !*quiet {
		fmt.Fprintln(os.Stderr, "Antigravity started before the gateway and did not load models; restarting it.")
	}
	return cmdRestartAntigravity([]string{"--yes"})
}
