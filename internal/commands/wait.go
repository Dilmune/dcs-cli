package commands

import (
	"context"
	"fmt"
	"time"

	"github.com/dilmune/dcs-cli/internal/client"
	"github.com/dilmune/dcs-cli/internal/ui"
)

const (
	waitPollInterval = 3 * time.Second
	waitTimeout      = 10 * time.Minute
)

func waitForCondition(message string, check func() (done bool, err error)) error {
	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()

	return ui.RunWithSpinner(message, func() error {
		return pollUntilDone(ctx, check)
	})
}

func pollUntilDone(ctx context.Context, check func() (bool, error)) error {
	for {
		done, err := check()
		if err != nil {
			return fmt.Errorf("poll check: %w", err)
		}
		if done {
			return nil
		}
		select {
		case <-ctx.Done():
			return &client.CLIError{Message: messageWaitTimedOut, Suggestion: hintWaitTimedOut}
		case <-time.After(waitPollInterval):
		}
	}
}
