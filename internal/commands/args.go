package commands

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"charm.land/huh/v2"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/dilmune/dcs-cli/internal/client"
	"github.com/dilmune/dcs-cli/internal/ui"
)

const (
	branchFlagName    = "branch"
	flagTerminator    = "--"
	apiKeyPrefix      = "dcs_"
	environmentAssign = "="
	outputFlagName    = "output"
	themeFlagName     = "theme"
	portFlagName      = "port"
	protocolFlagName  = "protocol"
	actionFlagName    = "action"
	fromFlagName      = "from"

	zshExpansionPrefix = "="
)

var shellSafeWord = regexp.MustCompile(`^[A-Za-z0-9_./:@%+=,-]+$`)

var secretFreeFlagTypes = []string{"bool", "count", "int", "int32", "int64", "uint", "uint32", "uint64", "float32", "float64"}

type typedArgsKey struct{}

func Execute(root *cobra.Command, typed []string) error {
	root.SetArgs(typed)
	return root.ExecuteContext(context.WithValue(context.Background(), typedArgsKey{}, typed))
}

func noArgs(cmd *cobra.Command, args []string) error {
	return rejectExtraArgs(cmd, args, 0)
}

func maxArgs(limit int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		return rejectExtraArgs(cmd, args, limit)
	}
}

func exactArgs(count int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if err := rejectExtraArgs(cmd, args, count); err != nil {
			return err
		}
		if len(args) < count {
			return missingArgument(cmd)
		}
		return nil
	}
}

func missingArgument(cmd *cobra.Command) error {
	return &client.CLIError{Message: messageMissingArgument, Suggestion: fmt.Sprintf(hintUsage, cmd.UseLine())}
}

func explainFlagError(cmd *cobra.Command, err error) error {
	return &client.CLIError{
		Message:    sentenceCase(err.Error()),
		Suggestion: fmt.Sprintf(hintSeeHelp, cmd.CommandPath()),
		Err:        err,
	}
}

func completionArgs(cmd *cobra.Command, args []string) error {
	if err := exactArgs(1)(cmd, args); err != nil {
		return err
	}
	return cobra.OnlyValidArgs(cmd, args)
}

func environmentAssignments(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return missingArgument(cmd)
	}
	for _, arg := range args {
		if !strings.Contains(arg, environmentAssign) {
			return fmt.Errorf("invalid environment assignment: expected KEY=VALUE")
		}
	}
	return nil
}

func helpTopic(cmd *cobra.Command, args []string) error {
	_, rest, err := cmd.Root().Find(args)
	if err != nil {
		return err
	}
	return rejectExtraArgs(cmd, rest, 0)
}

func deployArgs(cmd *cobra.Command, args []string) error {
	if len(args) == 1 && !cmd.Flags().Changed(branchFlagName) {
		word := args[0]
		if corrected, ok := correctedCommand(cmd, 0, "--"+branchFlagName, word); ok {
			return &client.CLIError{
				Message:    fmt.Sprintf(messageUnexpectedDeployArgument, ui.MaskAPIKeys(word)),
				Suggestion: fmt.Sprintf(hintDeployBranch, word, corrected),
			}
		}
	}
	return noArgs(cmd, args)
}

func rejectExtraArgs(cmd *cobra.Command, args []string, limit int) error {
	if len(args) <= limit {
		return nil
	}
	word := args[limit]
	failure := &client.CLIError{
		Message:    fmt.Sprintf(messageUnexpectedArgument, ui.MaskAPIKeys(word)),
		Suggestion: fmt.Sprintf(hintSeeHelp, cmd.CommandPath()),
	}
	if len(args) == limit+1 && canTakeAsServer(cmd) {
		if corrected, ok := correctedCommand(cmd, limit, "--"+serverFlagName, word); ok {
			failure.Suggestion = fmt.Sprintf(hintServerArgument, word, corrected)
		}
	}
	return failure
}

func canTakeAsServer(cmd *cobra.Command) bool {
	return cmd.Flags().Lookup(serverFlagName) != nil && !cmd.Flags().Changed(serverFlagName)
}

func canRepeatTypedWords(cmd *cobra.Command, typed []string) bool {
	safe := !slices.ContainsFunc(typed, carriesAPIKey) && !slices.ContainsFunc(typed, holdsControlCharacters)
	cmd.Flags().Visit(func(flag *pflag.Flag) {
		safe = safe && isRepeatableFlag(flag)
	})
	return safe
}

func carriesAPIKey(token string) bool {
	return strings.Contains(token, apiKeyPrefix)
}

func holdsControlCharacters(token string) bool {
	return strings.ContainsFunc(token, func(r rune) bool { return !unicode.IsGraphic(r) })
}

func isRepeatableFlag(flag *pflag.Flag) bool {
	switch flag.Name {
	case serverFlagName, branchFlagName, outputFlagName, themeFlagName:
		return true
	case portFlagName, protocolFlagName, actionFlagName, fromFlagName:
		return true
	}
	return slices.Contains(secretFreeFlagTypes, flag.Value.Type())
}

func correctedCommand(cmd *cobra.Command, argIndex int, flag, word string) (string, bool) {
	typed := typedArgs(cmd)
	positions, ok := positionalIndexes(typed, cmd.Flags())
	stray := len(strings.Fields(cmd.CommandPath())) - 1 + argIndex
	if !ok || word == "" || !canRepeatTypedWords(cmd, typed) || stray >= len(positions) || typed[positions[stray]] != word {
		return "", false
	}
	words := []string{cmd.Root().Name()}
	for i, token := range typed {
		if i == positions[stray] {
			words = append(words, flag)
		}
		words = append(words, shellQuote(token))
	}
	return strings.Join(words, " "), true
}

func typedArgs(cmd *cobra.Command) []string {
	ctx := cmd.Context()
	if ctx == nil {
		return nil
	}
	typed, _ := ctx.Value(typedArgsKey{}).([]string)
	return typed
}

func positionalIndexes(typed []string, flags *pflag.FlagSet) ([]int, bool) {
	var positions []int
	for i := 0; i < len(typed); i++ {
		token := typed[i]
		switch {
		case token == flagTerminator:
			return nil, false
		case strings.HasPrefix(token, flagTerminator):
			if takesNextToken(flags.Lookup(strings.TrimPrefix(token, flagTerminator))) {
				i++
			}
		case len(token) > 1 && token[0] == '-':
			if shorthandTakesNextToken(flags, token[1:]) {
				i++
			}
		default:
			positions = append(positions, i)
		}
	}
	return positions, true
}

func takesNextToken(flag *pflag.Flag) bool {
	return flag != nil && flag.NoOptDefVal == ""
}

func shorthandTakesNextToken(flags *pflag.FlagSet, cluster string) bool {
	for i := range len(cluster) {
		flag := flags.ShorthandLookup(cluster[i : i+1])
		if flag == nil {
			return false
		}
		if takesNextToken(flag) {
			return i == len(cluster)-1
		}
	}
	return false
}

func shellQuote(token string) string {
	if shellSafeWord.MatchString(token) && !strings.HasPrefix(token, zshExpansionPrefix) {
		return token
	}
	if name, value, found := strings.Cut(token, "="); found && strings.HasPrefix(name, flagTerminator) && shellSafeWord.MatchString(name) {
		return name + "=" + shellQuote(value)
	}
	return "'" + strings.ReplaceAll(token, "'", `'\''`) + "'"
}

func PrintFailure(err error) {
	if cause := client.Cause(err); debugMode && cause != nil {
		fmt.Fprintf(os.Stderr, "  [debug] %s\n", ui.EscapeUnprintable(ui.MaskAPIKeys(cause.Error())))
	}
	ui.PrintError(errors.New(ui.EscapeUnprintable(ui.MaskAPIKeys(presentable(err).Error()))))
}

func presentable(err error) error {
	if errors.Is(err, huh.ErrUserAborted) {
		return errors.New(messageCanceled)
	}
	var needsTerminal *ui.NonInteractiveError
	if errors.As(err, &needsTerminal) {
		return needsTerminal
	}
	return client.Presented(err)
}
