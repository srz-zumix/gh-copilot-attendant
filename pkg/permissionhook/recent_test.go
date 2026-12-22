//go:build darwin || linux

package permissionhook

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadRecentHookActivity(t *testing.T) {
	if !loggingSupported() {
		t.Skip("private hook logging is not supported in this build")
	}
	dir := t.TempDir()
	t.Setenv("COPILOT_HOME", dir)
	since := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	until := since.Add(24 * time.Hour)
	for _, record := range []HookRecord{
		{Version: 1, Timestamp: since.Add(-time.Second), Event: "preToolUse", Tool: "view", Decision: "none", DecisionReason: decisionReasonOutsideScope, Status: "success", Output: "not_attempted"},
		{Version: 1, Timestamp: since, Event: "preToolUse", Tool: "view", Decision: "none", DecisionReason: decisionReasonOutsideScope, Status: "success", Output: "not_attempted"},
		{Version: 1, Timestamp: since.Add(time.Hour), Event: "permissionRequest", Tool: "bash", Decision: "none", Status: "success", Output: "not_attempted"},
		{Version: 1, Timestamp: since.Add(2 * time.Hour), Event: "preToolUse", Tool: "view", Decision: "allow", DecisionReason: decisionReasonAllowMatched, Status: "success", Output: "write_succeeded", Target: "/private/fixture/path"},
		{Version: 1, Timestamp: until, Event: "preToolUse", Tool: "view", Decision: "deny", DecisionReason: decisionReasonDenyMatched, Status: "success", Output: "write_succeeded"},
	} {
		require.NoError(t, appendHookRecord(record))
	}
	path, err := HookLogPath()
	require.NoError(t, err)
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	require.NoError(t, err)
	_, err = file.WriteString("{malformed}\n" + strings.Repeat("x", maxRecordBytes+1) + "\n")
	require.NoError(t, err)
	require.NoError(t, file.Close())

	summary, err := ReadRecentHookActivity(path, since, until)
	require.NoError(t, err)
	require.True(t, summary.LogFound)
	assert.Equal(t, 2, summary.Malformed)
	require.Len(t, summary.Counts, 3)
	assert.Equal(t, HookEvaluationCount{
		Event: "permissionRequest", Tool: "bash", Decision: "none",
		Reason: decisionReasonUnknown, Status: "success", Count: 1,
	}, summary.Counts[0])
	assert.Equal(t, HookEvaluationCount{
		Event: "preToolUse", Tool: "view", Decision: "allow",
		Reason: decisionReasonAllowMatched, Status: "success", Count: 1,
	}, summary.Counts[1])
	assert.Equal(t, HookEvaluationCount{
		Event: "preToolUse", Tool: "view", Decision: "none",
		Reason: decisionReasonOutsideScope, Status: "success", Count: 1,
	}, summary.Counts[2])

	var output bytes.Buffer
	require.NoError(t, WriteStatus(&output, &HookStatus{Recent: summary}))
	assert.Contains(t, output.String(), "Evaluations: 3 (allow 1, deny 0, no decision 2)")
	assert.Contains(t, output.String(), "outside_scope_or_unresolvable: 1")
	assert.Contains(t, output.String(), "Malformed or oversized records skipped: 2")
	assert.NotContains(t, output.String(), "/private/fixture/path")
}

func TestReadRecentHookActivityMissingLogAndInvalidWindow(t *testing.T) {
	if !loggingSupported() {
		t.Skip("private hook logging is not supported in this build")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "missing.jsonl")
	since := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	summary, err := ReadRecentHookActivity(path, since, since.Add(time.Hour))
	require.NoError(t, err)
	assert.False(t, summary.LogFound)

	_, err = ReadRecentHookActivity(path, since, since)
	require.Error(t, err)
}

func TestHookRecordValidDecisionReason(t *testing.T) {
	record := HookRecord{
		Version: 1, Timestamp: time.Now(), Event: "preToolUse", Decision: "none",
		DecisionReason: decisionReasonNoMatchingRule, Status: "success", Output: "not_attempted",
	}
	assert.True(t, record.Valid())
	record.DecisionReason = "raw command content"
	assert.False(t, record.Valid())
}

func TestHookRecordValidNoDecisionWarningOutput(t *testing.T) {
	record := HookRecord{
		Version: 1, Timestamp: time.Now(), Event: "preToolUse", Decision: "none",
		DecisionReason: decisionReasonEvaluationIncomplete, Status: "success", Output: "write_succeeded",
	}
	assert.True(t, record.Valid())
	record.Status = "output_error"
	record.Output = "write_failed"
	assert.True(t, record.Valid())
	record.Output = "not_attempted"
	assert.False(t, record.Valid())
}
