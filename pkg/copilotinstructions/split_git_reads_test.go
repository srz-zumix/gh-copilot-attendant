package copilotinstructions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSplitGitReadsLifecycle(t *testing.T) {
	home := t.TempDir()
	t.Setenv("COPILOT_HOME", home)
	dir := filepath.Join(home, "instructions")
	wantPath := filepath.Join(dir, splitGitReadsFilename)

	path, installed, err := SplitGitReadsStatus()
	require.NoError(t, err)
	require.Equal(t, wantPath, path)
	require.False(t, installed)

	_, changed, err := SetSplitGitReads(false)
	require.NoError(t, err)
	require.False(t, changed)
	require.NoDirExists(t, dir)

	personal := filepath.Join(home, "copilot-instructions.md")
	const personalText = "Prefer small commits.\n"
	require.NoError(t, os.WriteFile(personal, []byte(personalText), 0o600))

	path, changed, err = SetSplitGitReads(true)
	require.NoError(t, err)
	require.Equal(t, wantPath, path)
	require.True(t, changed)
	data, err := os.ReadFile(wantPath)
	require.NoError(t, err)
	require.Equal(t, SplitGitReads, string(data))

	_, installed, err = SplitGitReadsStatus()
	require.NoError(t, err)
	require.True(t, installed)
	_, changed, err = SetSplitGitReads(true)
	require.NoError(t, err)
	require.False(t, changed)

	_, changed, err = SetSplitGitReads(false)
	require.NoError(t, err)
	require.True(t, changed)
	require.NoFileExists(t, wantPath)
	data, err = os.ReadFile(personal)
	require.NoError(t, err)
	require.Equal(t, personalText, string(data))
}

func TestSplitGitReadsRefusesConflictingFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("COPILOT_HOME", home)
	dir := filepath.Join(home, "instructions")
	require.NoError(t, os.Mkdir(dir, 0o700))
	path := filepath.Join(dir, splitGitReadsFilename)

	t.Run("edited instruction", func(t *testing.T) {
		edited := strings.Replace(SplitGitReads, "`git diff`", "`git show`", 1)
		require.NoError(t, os.WriteFile(path, []byte(edited), 0o600))
		_, _, err := SplitGitReadsStatus()
		require.ErrorContains(t, err, "not the unmodified managed instruction file")
		for _, enable := range []bool{true, false} {
			_, changed, err := SetSplitGitReads(enable)
			require.Error(t, err)
			require.False(t, changed)
		}
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		require.Equal(t, edited, string(data))
		require.NoError(t, os.Remove(path))
	})

	t.Run("symbolic link", func(t *testing.T) {
		target := filepath.Join(home, "another-instruction.md")
		require.NoError(t, os.WriteFile(target, []byte(SplitGitReads), 0o600))
		if err := os.Symlink(target, path); err != nil {
			t.Skipf("cannot create symlink: %v", err)
		}
		for _, enable := range []bool{true, false} {
			_, changed, err := SetSplitGitReads(enable)
			require.ErrorContains(t, err, "not the unmodified managed instruction file")
			require.False(t, changed)
		}
		got, err := os.Readlink(path)
		require.NoError(t, err)
		require.Equal(t, target, got)
		data, err := os.ReadFile(target)
		require.NoError(t, err)
		require.Equal(t, SplitGitReads, string(data))
	})
}

func TestInstallSplitGitReadsDoesNotReplaceDestination(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, splitGitReadsFilename)
	const existing = "Review the diff before committing.\n"
	require.NoError(t, os.WriteFile(path, []byte(existing), 0o600))

	require.ErrorIs(t, installSplitGitReads(path), os.ErrExist)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, existing, string(data))
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
}
