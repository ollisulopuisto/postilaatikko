//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const (
	updateServiceName = "postilaatikko-helper-update.service"
	updateTimerName   = "postilaatikko-helper-update.timer"
)

func renderUpdateUnits(binary string) (service, timer string) {
	service = "[Unit]\nDescription=Update the Postilaatikko helper from GitHub releases\nWants=network-online.target\nAfter=network-online.target\n\n" +
		"[Service]\nType=oneshot\nExecStart=" + quoteSystemdArg(binary) + " update --restart\n"
	timer = "[Unit]\nDescription=Daily Postilaatikko helper update check\n\n" +
		"[Timer]\nOnCalendar=daily\nRandomizedDelaySec=4h\nPersistent=true\n\n[Install]\nWantedBy=timers.target\n"
	return service, timer
}

// installUpdateTimer installs a daily user timer that runs `update --restart`,
// replacing an earlier copy. It only ever installs the latest stable release
// whose binary matches SHA256SUMS and runs on this computer.
func installUpdateTimer(ctx context.Context) error {
	unitPath, err := systemdUnitPath()
	if err != nil {
		return err
	}
	binary, err := os.Executable()
	if err != nil {
		return err
	}
	if binary, err = filepath.EvalSymlinks(binary); err != nil {
		return err
	}
	if err := removeUpdateTimer(ctx); err != nil {
		return err
	}
	directory := filepath.Dir(unitPath)
	service, timer := renderUpdateUnits(binary)
	for name, content := range map[string]string{updateServiceName: service, updateTimerName: timer} {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(content), 0o600); err != nil {
			return err
		}
	}
	for _, args := range [][]string{{"--user", "daemon-reload"}, {"--user", "enable", "--now", updateTimerName}} {
		if output, err := runSystemctl(ctx, args...); err != nil {
			return fmt.Errorf("update timer saved but systemctl %v failed: %s: %w", args, output, err)
		}
	}
	return nil
}

func removeUpdateTimer(ctx context.Context) error {
	unitPath, err := systemdUnitPath()
	if err != nil {
		return err
	}
	directory := filepath.Dir(unitPath)
	timerPath := filepath.Join(directory, updateTimerName)
	if _, err := os.Lstat(timerPath); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if output, err := runSystemctl(ctx, "--user", "disable", "--now", updateTimerName); err != nil {
		return fmt.Errorf("disable update timer: %s: %w", output, err)
	}
	for _, name := range []string{updateTimerName, updateServiceName} {
		if err := os.Remove(filepath.Join(directory, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	_, _ = runSystemctl(ctx, "--user", "daemon-reload")
	return nil
}
