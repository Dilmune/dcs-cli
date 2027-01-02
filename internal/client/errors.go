package client

import (
	"errors"
	"fmt"
	"net/url"
)

var (
	ErrUnreachable   = errors.New("the API could not be reached")
	ErrServerFailure = errors.New("the API answered with a server error")
)

type CLIError struct {
	Message    string
	Suggestion string
	Err        error
}

func (e *CLIError) Error() string {
	if e.Suggestion != "" {
		return fmt.Sprintf("%s\n\n  %s", e.Message, e.Suggestion)
	}
	return e.Message
}

func (e *CLIError) Unwrap() error {
	return e.Err
}

var (
	ErrInsecureRedirect = &CLIError{
		Message:    "Refusing an HTTPS-to-HTTP redirect.",
		Suggestion: "Check the API endpoint or contact Dilmune support.",
	}
	ErrNotAuthenticated = &CLIError{
		Message:    "Not authenticated.",
		Suggestion: "Run 'dcs login' to get started.",
	}
	ErrEnvAPIKeyRejected = &CLIError{
		Message:    "The API key in DCS_API_KEY was rejected.",
		Suggestion: "Check its value, or create a new key in the portal under Settings, API Keys, and set DCS_API_KEY to it.",
		Err:        ErrNotAuthenticated,
	}
	ErrNoProjectConfig = &CLIError{
		Message:    "No .dcs.json found in the current directory.",
		Suggestion: "Run 'dcs init' to link this directory to a project.",
	}
	ErrForbidden = &CLIError{
		Message:    "Permission denied.",
		Suggestion: "Your API key may not have access to this resource.",
	}
	ErrRateLimited = &CLIError{
		Message:    "Too many requests.",
		Suggestion: "Slow down and try again in a moment.",
	}
)

func Presented(err error) error {
	var cliErr *CLIError
	if errors.As(err, &cliErr) {
		return cliErr
	}
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr
	}
	return err
}

func Reason(err error) string {
	var cliErr *CLIError
	if errors.As(err, &cliErr) {
		return cliErr.Message
	}
	return Presented(err).Error()
}

func UnreadableReply(err error) error {
	return &CLIError{
		Message:    "Could not read the reply from Dilmune Cloud.",
		Suggestion: "Try again. If it keeps failing, check for a newer version of dcs.",
		Err:        err,
	}
}

func unreadableReplyTo(change bool, err error) error {
	if !change {
		return UnreadableReply(err)
	}
	return &CLIError{
		Message:    "The request was sent, but the reply could not be read. It may have worked.",
		Suggestion: "Check whether it worked before you run it again.",
		Err:        err,
	}
}

func WithoutURL(err error) error {
	var requestErr *url.Error
	if errors.As(err, &requestErr) {
		return requestErr.Err
	}
	return err
}

func Cause(err error) error {
	var cliErr *CLIError
	if errors.As(err, &cliErr) {
		return cliErr.Err
	}
	return nil
}

func unreachable(err error) error {
	return &CLIError{
		Message:    fmt.Sprintf("Could not reach Dilmune Cloud: %v", WithoutURL(err)),
		Suggestion: "Check your internet connection or API status at status.dilmune.com",
		Err:        fmt.Errorf("%w: %w", ErrUnreachable, err),
	}
}
