// Package copilotinstructions manages optional user-level Copilot CLI instructions.
package copilotinstructions

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/srz-zumix/go-gh-extension/pkg/copilotext"
)

const splitGitReadsFilename = "gh-copilot-attendant-split-git-reads.instructions.md"

// SplitGitReads is the reusable instruction text for Copilot CLI and the app.
const SplitGitReads = "When running read-only `git status` or `git diff`, use a separate Bash call\n" +
	"from commands that write files or change repository state. Keep the same\n" +
	"working directory, execution order, and success/failure conditions. If a\n" +
	"pipeline or chained command cannot be split without changing its behavior,\n" +
	"keep it together. Do not change approval or sandbox requirements.\n"

func splitGitReadsPath() (string, error) {
	home, err := copilotext.CopilotHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "instructions", splitGitReadsFilename), nil
}

// SplitGitReadsStatus reports whether the managed instruction file is installed.
func SplitGitReadsStatus() (path string, installed bool, err error) {
	path, err = splitGitReadsPath()
	if err != nil {
		return "", false, err
	}
	installed, err = splitGitReadsInstalled(path)
	return path, installed, err
}

func splitGitReadsInstalled(path string) (bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	conflict := fmt.Errorf("%s is not the unmodified managed instruction file; inspect it manually", path)
	if !info.Mode().IsRegular() || info.Size() != int64(len(SplitGitReads)) {
		return false, conflict
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	if string(data) != SplitGitReads {
		return false, conflict
	}
	return true, nil
}

// SetSplitGitReads installs or removes only this command's managed instruction.
func SetSplitGitReads(enable bool) (path string, changed bool, err error) {
	path, installed, err := SplitGitReadsStatus()
	if err != nil || installed == enable {
		return path, false, err
	}
	if !enable {
		err := os.Remove(path)
		if errors.Is(err, os.ErrNotExist) {
			return path, false, nil
		}
		return path, err == nil, err
	}
	err = installSplitGitReads(path)
	if errors.Is(err, os.ErrExist) {
		installed, statusErr := splitGitReadsInstalled(path)
		if statusErr != nil || installed {
			return path, false, statusErr
		}
	}
	return path, err == nil, err
}

func installSplitGitReads(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".gh-copilot-attendant-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	_, writeErr := file.WriteString(SplitGitReads)
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	// Publish the complete file without replacing a concurrently created destination.
	return os.Link(file.Name(), path)
}
