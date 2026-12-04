package app

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/ollisulopuisto/postilaatikko/internal/proofread"
)

// ProofreaderStatus is what Settings → Oikoluku shows about Punakynä.
type ProofreaderStatus struct {
	Enabled   bool   `json:"enabled"`
	Installed bool   `json:"installed"`
	Running   bool   `json:"running"`
	Path      string `json:"path"`
	Error     string `json:"error"`
}

var proofreaderOnce sync.Mutex

// punakynaArgs turn on Punakynä's style advice (owner 2026-12-04): actor
// clarity and long sentences over 25 words.
var punakynaArgs = []string{"--prefer-active", "--max-sentence-words", "25"}

func (a *App) proofreadManager() *proofread.Manager {
	proofreaderOnce.Lock()
	defer proofreaderOnce.Unlock()
	if a.proofreader == nil {
		a.proofreader = proofread.NewManager(proofread.Options{Args: punakynaArgs, IdleFor: 5 * time.Minute})
	}
	return a.proofreader
}

func (a *App) proofreaderEnabled() bool {
	if a.settingsStore == nil {
		return true
	}
	enabled, err := a.settingsStore.GetProofreaderEnabled()
	return err != nil || enabled
}

// Proofread checks Finnish text with Punakynä, started on demand and stopped
// after five idle minutes. Off or not installed returns no suggestions, so the
// composer keeps its built-in checker.
func (a *App) Proofread(text string) ([]proofread.Suggestion, error) {
	if !a.proofreaderEnabled() || text == "" {
		return []proofread.Suggestion{}, nil
	}
	ctx, cancel := context.WithTimeout(a.accountContext(), 30*time.Second)
	defer cancel()
	suggestions, err := a.proofreadManager().Check(ctx, text)
	if errors.Is(err, proofread.ErrNotInstalled) {
		return []proofread.Suggestion{}, nil
	}
	return suggestions, err
}

// GetProofreaderStatus reports the setting and the Punakynä install.
func (a *App) GetProofreaderStatus() (ProofreaderStatus, error) {
	st := a.proofreadManager().Status()
	return ProofreaderStatus{Enabled: a.proofreaderEnabled(), Installed: st.Installed, Running: st.Running, Path: st.Path, Error: st.Error}, nil
}

// SetProofreaderEnabled turns Punakynä on or off; off stops it at once.
func (a *App) SetProofreaderEnabled(enabled bool) error {
	if err := a.settingsStore.SetProofreaderEnabled(enabled); err != nil {
		return err
	}
	if !enabled {
		a.stopProofreader()
	}
	return nil
}

func (a *App) stopProofreader() {
	proofreaderOnce.Lock()
	manager := a.proofreader
	proofreaderOnce.Unlock()
	if manager != nil {
		manager.Stop()
	}
}
