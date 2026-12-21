package permissionhook

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"time"
)

const maxRecentHookLogBytes = 64 << 20

// RecentHookActivity summarizes hook evaluations recorded in a time window.
type RecentHookActivity struct {
	Since        time.Time
	Until        time.Time
	LogFound     bool
	SkippedBytes int64
	Malformed    int
	Counts       []HookEvaluationCount
}

// HookEvaluationCount groups recorded evaluations without exposing request data.
type HookEvaluationCount struct {
	Event    string
	Tool     string
	Decision string
	Reason   string
	Status   string
	Count    int
}

// ReadRecentHookActivity reads a bounded snapshot of the private hook log.
func ReadRecentHookActivity(path string, since, until time.Time) (*RecentHookActivity, error) {
	if since.IsZero() || until.IsZero() || !since.Before(until) {
		return nil, errors.New("recent hook activity requires a valid time window")
	}
	summary := &RecentHookActivity{Since: since, Until: until}
	file, err := OpenHookLog(path)
	if errors.Is(err, os.ErrNotExist) {
		return summary, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat hook log: %w", err)
	}
	summary.LogFound = true
	offset := info.Size() - maxRecentHookLogBytes
	if offset < 0 {
		offset = 0
	}
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return nil, fmt.Errorf("seek hook log: %w", err)
	}
	summary.SkippedBytes = offset
	reader := bufio.NewReader(io.LimitReader(file, info.Size()-offset))
	if offset > 0 {
		previous := []byte{0}
		if _, err := file.ReadAt(previous, offset-1); err != nil {
			return nil, fmt.Errorf("read hook log boundary: %w", err)
		}
		if previous[0] != '\n' {
			_, _, skipped, err := readHookLogLine(reader)
			summary.SkippedBytes += int64(skipped)
			if err != nil && !errors.Is(err, io.EOF) {
				return nil, fmt.Errorf("read hook log: %w", err)
			}
			if errors.Is(err, io.EOF) {
				return summary, nil
			}
		}
	}

	counts := make(map[HookEvaluationCount]int)
	for {
		line, oversized, _, err := readHookLogLine(reader)
		if errors.Is(err, io.EOF) {
			if len(line) > 0 || oversized {
				summary.Malformed++
			}
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read hook log: %w", err)
		}
		if oversized {
			summary.Malformed++
			continue
		}
		line = bytes.TrimSuffix(line, []byte{'\n'})
		if len(line) == 0 {
			continue
		}
		var record HookRecord
		if json.Unmarshal(line, &record) != nil || !record.Valid() {
			summary.Malformed++
			continue
		}
		if record.Timestamp.Before(since) || !record.Timestamp.Before(until) {
			continue
		}
		if record.DecisionReason == "" {
			record.DecisionReason = decisionReasonUnknown
		}
		key := HookEvaluationCount{
			Event: record.Event, Tool: record.Tool, Decision: record.Decision,
			Reason: record.DecisionReason, Status: record.Status,
		}
		counts[key]++
	}
	for key, count := range counts {
		key.Count = count
		summary.Counts = append(summary.Counts, key)
	}
	sort.Slice(summary.Counts, func(i, j int) bool {
		a, b := summary.Counts[i], summary.Counts[j]
		if a.Event != b.Event {
			return a.Event < b.Event
		}
		if a.Tool != b.Tool {
			return a.Tool < b.Tool
		}
		if a.Decision != b.Decision {
			return a.Decision < b.Decision
		}
		if a.Reason != b.Reason {
			return a.Reason < b.Reason
		}
		return a.Status < b.Status
	})
	return summary, nil
}

func readHookLogLine(reader *bufio.Reader) ([]byte, bool, int, error) {
	var line []byte
	oversized := false
	size := 0
	for {
		part, err := reader.ReadSlice('\n')
		size += len(part)
		if !oversized {
			if len(line)+len(part) > maxRecordBytes+1 {
				oversized = true
				line = nil
			} else {
				line = append(line, part...)
			}
		}
		switch {
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case err != nil:
			return line, oversized, size, err
		default:
			return line, oversized, size, nil
		}
	}
}
