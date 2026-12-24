//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

func platformRestartHost(base, _ string) restartHost {
	return restartHost{
		Find: func() ([]appInstance, error) {
			// The Desktop App and the VS Code-based Antigravity IDE; the IDE's
			// hub (agy.exe --hub) inherits the environment of the IDE process.
			ps := `Get-CimInstance Win32_Process -Filter "Name='Antigravity.exe' OR Name='Antigravity IDE.exe'" | Select-Object ProcessId,ParentProcessId,ExecutablePath,CommandLine | ConvertTo-Json -Compress`
			out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", ps).Output()
			if err != nil {
				return nil, err
			}
			procs, err := parseWindowsProcs(out)
			if err != nil {
				return nil, err
			}
			return rootInstances(procs), nil
		},
		Quit: func(i appInstance) error {
			// No /F: a normal close, so Antigravity can handle save prompts.
			return exec.Command("taskkill", "/PID", strconv.Itoa(i.PID), "/T").Run()
		},
		Launch: func(i appInstance, env []string) (func() bool, error) {
			// Start the executable directly (not via `cmd /c start`): the child must
			// inherit our merged environment (CLOUD_CODE_URL, GEMINI_API_KEY, …) and
			// keep the original flags (e.g. the debug port launcher). ShellExecute
			// relaunches were losing the hook environment, leaving the picker empty.
			cmd := exec.Command(i.Exe, i.Args...)
			cmd.Env = mergeWindowsEnv(os.Environ(), env)
			cmd.Dir = filepath.Dir(i.Exe)
			if err := cmd.Start(); err != nil {
				return nil, fmt.Errorf("%w", err)
			}
			return nil, nil
		},
	}
}

// mergeWindowsEnv replaces any inherited variable that the gateway also sets, so an
// older value in the service environment cannot shadow the current gateway endpoint.
func mergeWindowsEnv(base, overrides []string) []string {
	overrideKeys := make(map[string]bool, len(overrides))
	for _, entry := range overrides {
		if key, _, ok := strings.Cut(entry, "="); ok {
			overrideKeys[strings.ToUpper(key)] = true
		}
	}
	out := make([]string, 0, len(base)+len(overrides))
	for _, entry := range base {
		if key, _, ok := strings.Cut(entry, "="); ok && overrideKeys[strings.ToUpper(key)] {
			continue
		}
		out = append(out, entry)
	}
	return append(out, overrides...)
}
