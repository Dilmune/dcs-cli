package commands

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/dilmune/dcs-cli/internal/client"
	"github.com/dilmune/dcs-cli/internal/config"
)

func linkedProject() (config.ProjectConfig, error) {
	dir, err := os.Getwd()
	if err != nil {
		return config.ProjectConfig{}, fmt.Errorf("find the current directory: %w", err)
	}
	path := config.ProjectFilePath(dir)
	project, err := config.LoadProjectConfig(dir)
	if err == nil {
		return *project, nil
	}
	if isAbsent(path) {
		return config.ProjectConfig{}, nil
	}
	return config.ProjectConfig{}, unusableProjectFile(path, err)
}

func isAbsent(path string) bool {
	_, err := os.Lstat(path)
	return errors.Is(err, fs.ErrNotExist)
}

func unusableProjectFile(path string, err error) *client.CLIError {
	failure := &client.CLIError{Suggestion: fmt.Sprintf(hintProjectRewrite, path), Err: err, Verbatim: true}
	var syntax *config.ProjectSyntaxError
	var wrongType *json.UnmarshalTypeError
	var unreadable *fs.PathError
	switch {
	case errors.As(err, &syntax):
		failure.Message = fmt.Sprintf(messageProjectNotJSON, syntax.Line, syntax.Column)
	case errors.As(err, &wrongType) && wrongType.Field != "":
		failure.Message = fmt.Sprintf(messageProjectWrongType, wrongType.Field)
	case errors.As(err, &unreadable):
		failure.Message = fmt.Sprintf(messageProjectUnreadable, unreadable.Err)
		failure.Suggestion = fmt.Sprintf(hintProjectCheckAccess, path)
	default:
		failure.Message = messageProjectNotObject
	}
	return failure
}
