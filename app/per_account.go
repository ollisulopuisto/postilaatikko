package app

import (
	"fmt"
	"sync"

	"github.com/ollisulopuisto/postilaatikko/internal/account"
)

type accountAnswer[T any] struct {
	value T
	err   error
}

// askPerAccount asks about every account at the same time, so that several
// accounts at a remote helper take one wait, not one each. The answers are in
// the order of the accounts.
func askPerAccount[T any](accounts []*account.Account, ask func(*account.Account) (T, error)) []accountAnswer[T] {
	answers := make([]accountAnswer[T], len(accounts))
	var all sync.WaitGroup
	for i, item := range accounts {
		all.Go(func() {
			// Wails catches a panic only in the goroutine it started itself.
			defer func() {
				if r := recover(); r != nil {
					answers[i].err = fmt.Errorf("unexpected failure: %v", r)
				}
			}()
			answers[i].value, answers[i].err = ask(item)
		})
	}
	all.Wait()
	return answers
}
