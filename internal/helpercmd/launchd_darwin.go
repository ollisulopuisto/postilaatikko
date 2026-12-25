//go:build darwin

package helpercmd

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/alwayson"
)

const agentLabel = "fi.postilaatikko.send-later"

func launchAgentPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", agentLabel+".plist"), nil
}

// agentProgram returns the program that launchd is to start: this one or, inside
// the macOS app, the launcher beside it. The app's own program would open a
// window, and an app from before the launcher has the helper at the same path.
func agentProgram() (string, error) {
	program, err := executablePath()
	if err != nil {
		return "", err
	}
	program, err = filepath.EvalSymlinks(program)
	if err != nil || !inApp {
		return program, err
	}
	launcher := filepath.Join(filepath.Dir(program), programName)
	info, err := os.Stat(launcher)
	if err != nil {
		return "", fmt.Errorf("find the helper in the Postilaatikko app: %w", err)
	}
	if !info.Mode().IsRegular() || info.Mode()&0111 == 0 {
		return "", errors.New("the helper in the Postilaatikko app is not a program")
	}
	return launcher, nil
}

func installAgent(ctx context.Context, identity, _ string, data, queue, listen, cert, key string, allowedHosts []string, withSync bool, apiConfig apiListenerConfig, gmailPush alwayson.GmailPushConfig) error {
	if err := validateListener(listen, cert, key, allowedHosts); err != nil {
		return err
	}
	if err := apiConfig.validate(); err != nil {
		return err
	}
	path, err := launchAgentPath()
	if err != nil {
		return err
	}
	if _, err := os.Lstat(path); err == nil {
		return errors.New("Send Later login agent already exists; stop/uninstall it before changing its configuration")
	}
	binary, err := agentProgram()
	if err != nil {
		return err
	}
	arguments := []string{binary, "serve", "--identity", identity, "--data", data, "--queue", queue, "--listen", listen, "--api-listen", apiConfig.address}
	if withSync {
		arguments = append(arguments, "--sync")
	}
	if gmailPush.ProjectID != "" {
		arguments = append(arguments, "--gmail-pubsub-project", gmailPush.ProjectID, "--gmail-pubsub-topic", gmailPush.Topic, "--gmail-pubsub-subscription", gmailPush.Subscription)
		if gmailPush.CredentialsFile != "" {
			arguments = append(arguments, "--gmail-pubsub-credentials", gmailPush.CredentialsFile)
		}
	}
	if cert != "" {
		arguments = append(arguments, "--tls-cert", cert, "--tls-key", key)
	}
	for _, host := range allowedHosts {
		arguments = append(arguments, "--allowed-host", host)
	}
	if apiConfig.cert != "" {
		arguments = append(arguments, "--api-tls-cert", apiConfig.cert, "--api-tls-key", apiConfig.key)
	}
	for _, host := range apiConfig.allowedHost {
		arguments = append(arguments, "--api-allowed-host", host)
	}
	var document bytes.Buffer
	document.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<!DOCTYPE plist PUBLIC \"-//Apple//DTD PLIST 1.0//EN\" \"http://www.apple.com/DTDs/PropertyList-1.0.dtd\">\n<plist version=\"1.0\"><dict>\n")
	document.WriteString("<key>Label</key><string>" + agentLabel + "</string>\n<key>ProgramArguments</key><array>\n")
	for _, argument := range arguments {
		document.WriteString("<string>")
		if err := xml.EscapeText(&document, []byte(argument)); err != nil {
			return err
		}
		document.WriteString("</string>\n")
	}
	document.WriteString("</array>\n<key>RunAtLoad</key><true/>\n<key>KeepAlive</key><true/>\n<key>ThrottleInterval</key><integer>30</integer>\n</dict></plist>\n")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if _, err := file.Write(document.Bytes()); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	commandContext, done := context.WithTimeout(ctx, 10*time.Second)
	defer done()
	output, err := exec.CommandContext(commandContext, "launchctl", "bootstrap", "gui/"+strconv.Itoa(os.Getuid()), path).CombinedOutput()
	if err != nil {
		return fmt.Errorf("launch agent saved but bootstrap failed: %s: %w", string(output), err)
	}
	return nil
}

func getAgentStatus(ctx context.Context) (helperAgentStatus, error) {
	status := helperAgentStatus{Supported: true}
	path, err := launchAgentPath()
	if err != nil {
		return status, err
	}
	_, err = os.Stat(path)
	if err == nil {
		status.Installed = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return status, err
	}
	service := "gui/" + strconv.Itoa(os.Getuid()) + "/" + agentLabel
	commandContext, done := context.WithTimeout(ctx, 5*time.Second)
	defer done()
	if err := exec.CommandContext(commandContext, "launchctl", "print", service).Run(); err == nil {
		status.Running = true
	}
	return status, nil
}

func startAgent(ctx context.Context) error {
	status, err := getAgentStatus(ctx)
	if err != nil {
		return fmt.Errorf("inspect helper login agent: %w", err)
	}
	if !status.Installed {
		return errors.New("helper login agent is not installed")
	}
	if status.Running {
		return nil
	}
	path, err := launchAgentPath()
	if err != nil {
		return err
	}
	commandContext, done := context.WithTimeout(ctx, 10*time.Second)
	defer done()
	output, err := exec.CommandContext(commandContext, "launchctl", "bootstrap", "gui/"+strconv.Itoa(os.Getuid()), path).CombinedOutput()
	if err != nil {
		return fmt.Errorf("start helper login agent: %s: %w", string(output), err)
	}
	return nil
}

func stopAgent(ctx context.Context) error {
	status, err := getAgentStatus(ctx)
	if err != nil {
		return fmt.Errorf("inspect helper login agent: %w", err)
	}
	if !status.Running {
		return nil
	}
	service := "gui/" + strconv.Itoa(os.Getuid()) + "/" + agentLabel
	commandContext, done := context.WithTimeout(ctx, 10*time.Second)
	defer done()
	output, err := exec.CommandContext(commandContext, "launchctl", "bootout", service).CombinedOutput()
	if err != nil {
		return fmt.Errorf("stop helper login agent: %s: %w", string(output), err)
	}
	return nil
}

func uninstallAgent(ctx context.Context) error {
	path, err := launchAgentPath()
	if err != nil {
		return err
	}
	if err := stopAgent(ctx); err != nil {
		return fmt.Errorf("stop helper agent before removing its configuration: %w", err)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
