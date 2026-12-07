package securitytelemetry

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type lineParser func(string, time.Time) (rawEvent, bool, error)

func (s *Service) runFileCollector(ctx context.Context, sensor, checkpointName, path string, parser lineParser) {
	ticker := time.NewTicker(time.Duration(s.cfg.PollIntervalSeconds) * time.Second)
	defer ticker.Stop()
	for {
		s.pollFile(ctx, sensor, checkpointName, path, parser)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Service) pollFile(ctx context.Context, sensor, checkpointName, path string, parser lineParser) {
	file, info, inode, err := openRegularLog(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.updateSensor(sensor, "unavailable", sensorDisplayName(sensor)+" log is not installed or readable.", nil, false)
		} else {
			s.updateSensor(sensor, "degraded", sensorDisplayName(sensor)+" log failed a safety check.", nil, false)
		}
		return
	}
	defer file.Close()

	checkpoint, exists, err := s.store.checkpoint(ctx, checkpointName)
	if err != nil {
		s.updateSensor(sensor, "degraded", "Collector checkpoint could not be read.", nil, false)
		return
	}
	offset := checkpoint.Offset
	if !exists || checkpoint.Inode != inode || offset > info.Size() {
		// A first poll reads only a bounded recent tail; rotation/truncation begins
		// at byte zero. If the tail starts mid-line, discard that fragment.
		if !exists && info.Size() > s.cfg.InitialReadBytes {
			offset = info.Size() - s.cfg.InitialReadBytes
		} else {
			offset = 0
		}
	}
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		s.updateSensor(sensor, "degraded", "Collector could not seek to its sanitized checkpoint.", nil, false)
		return
	}
	maxReadable := info.Size() - offset
	if maxReadable < 0 {
		maxReadable = 0
	}
	if maxReadable > s.cfg.MaxReadBytesPerPoll {
		maxReadable = s.cfg.MaxReadBytesPerPoll
	}
	buffer, err := io.ReadAll(io.LimitReader(file, maxReadable))
	if err != nil {
		s.updateSensor(sensor, "degraded", "Collector could not read its bounded input window.", nil, false)
		return
	}
	if len(buffer) == 0 {
		s.updateSensor(sensor, "healthy", "Local sensor log is readable; no new complete records were found.", nil, true)
		return
	}
	if !exists && offset > 0 {
		if newline := bytes.IndexByte(buffer, '\n'); newline >= 0 {
			offset += int64(newline + 1)
			buffer = buffer[newline+1:]
		} else {
			_ = s.store.saveCheckpoint(ctx, checkpointName, fileCheckpoint{Inode: inode, Offset: offset + int64(len(buffer))})
			s.updateSensor(sensor, "degraded", "An overlong initial sensor fragment was dropped at the bounded read limit.", nil, false)
			return
		}
	}
	lastNewline := bytes.LastIndexByte(buffer, '\n')
	if lastNewline < 0 {
		// Never checkpoint a partial final record; it will be retried when the
		// writer completes it.
		if int64(len(buffer)) >= s.cfg.MaxReadBytesPerPoll {
			_ = s.store.saveCheckpoint(ctx, checkpointName, fileCheckpoint{Inode: inode, Offset: offset + int64(len(buffer))})
			s.updateSensor(sensor, "degraded", "An overlong unterminated sensor record was dropped at the bounded read limit.", nil, false)
		}
		return
	}
	complete := buffer[:lastNewline+1]
	safeConsumed := int64(0)
	malformed := 0
	transientFailure := false
	for _, record := range bytes.SplitAfter(complete, []byte{'\n'}) {
		if len(record) == 0 {
			continue
		}
		if len(record) > s.cfg.MaxLineBytes {
			malformed++
			safeConsumed += int64(len(record))
			continue
		}
		line := strings.TrimSuffix(string(record), "\n")
		if strings.TrimSpace(line) == "" {
			safeConsumed += int64(len(record))
			continue
		}
		event, accepted, parseErr := parser(line, time.Now().UTC())
		if parseErr != nil {
			malformed++
			safeConsumed += int64(len(record))
			continue
		}
		if !accepted {
			safeConsumed += int64(len(record))
			continue
		}
		if err := s.ingest(ctx, event); err != nil {
			var permanent *permanentIngestError
			if errors.As(err, &permanent) {
				malformed++
				safeConsumed += int64(len(record))
				continue
			}
			malformed++
			transientFailure = true
			break
		}
		safeConsumed += int64(len(record))
	}
	if err := s.store.saveCheckpoint(ctx, checkpointName, fileCheckpoint{Inode: inode, Offset: offset + safeConsumed}); err != nil {
		s.updateSensor(sensor, "degraded", "Collector checkpoint could not be advanced.", nil, false)
		return
	}
	if transientFailure {
		s.updateSensor(sensor, "degraded", "A sanitized observation could not be stored; collection will retry from the last safe checkpoint.", nil, false)
	} else if malformed > 0 {
		s.updateSensor(sensor, "degraded", fmt.Sprintf("%d malformed or rejected sensor records were skipped.", malformed), nil, true)
	} else {
		s.updateSensor(sensor, "healthy", "Local sensor feed is readable and current.", nil, true)
	}
}

func openRegularLog(path string) (*os.File, os.FileInfo, uint64, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, nil, 0, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, nil, 0, errors.New("sensor log must be a non-symlink regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, 0, err
	}
	openedInfo, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, nil, 0, err
	}
	if !os.SameFile(info, openedInfo) || !openedInfo.Mode().IsRegular() {
		file.Close()
		return nil, nil, 0, errors.New("sensor log changed during open")
	}
	stat, ok := openedInfo.Sys().(*syscall.Stat_t)
	if !ok {
		file.Close()
		return nil, nil, 0, errors.New("sensor log inode is unavailable")
	}
	return file, openedInfo, stat.Ino, nil
}

func sensorDisplayName(sensor string) string {
	if sensor == SensorFail2Ban {
		return "Fail2Ban"
	}
	return "Suricata"
}

func regularLogAvailable(path string) bool {
	file, _, _, err := openRegularLog(path)
	if err != nil {
		return false
	}
	_ = file.Close()
	return true
}

func (s *Service) runFail2BanJournal(ctx context.Context) {
	// Journal collection is a bounded background fallback only. It is never
	// invoked by an HTTP request and uses a fixed executable and fixed arguments.
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	cursor, err := s.store.cursor(ctx, "fail2ban-journal")
	if err != nil {
		s.updateSensor(SensorFail2Ban, "degraded", "Fail2Ban journal cursor could not be read.", nil, false)
		cursor = ""
	}
	for {
		pollCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		if !fail2BanServiceActive(pollCtx) {
			cancel()
			s.updateSensor(SensorFail2Ban, "unavailable", "Fail2Ban service is not installed and active.", nil, false)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				continue
			}
		}
		args := fail2BanJournalArgs(cursor)
		command := exec.CommandContext(pollCtx, "/usr/bin/journalctl", args...)
		stdout, pipeErr := command.StdoutPipe()
		var output []byte
		err = nil
		if pipeErr == nil {
			err = command.Start()
		}
		if pipeErr != nil {
			err = pipeErr
		}
		truncated := false
		if pipeErr == nil && err == nil {
			output, err = io.ReadAll(io.LimitReader(stdout, s.cfg.MaxReadBytesPerPoll+1))
			if len(output) > int(s.cfg.MaxReadBytesPerPoll) {
				truncated = true
				// Stop the producer immediately instead of waiting with a full pipe.
				// A truncated journal batch is never ingested because its final cursor
				// and record boundaries cannot be trusted.
				cancel()
			}
			waitErr := command.Wait()
			if err == nil && !truncated {
				err = waitErr
			}
		}
		cancel()
		if truncated {
			s.updateSensor(SensorFail2Ban, "degraded", "Fail2Ban journal output exceeded the bounded poll size; no partial records were accepted.", nil, false)
		} else if err != nil {
			s.updateSensor(SensorFail2Ban, "unavailable", "Fail2Ban journal is not readable; configure a regular log path or journal permission.", nil, false)
		} else {
			nextCursor, degraded := s.processJournalOutput(ctx, output, cursor)
			if nextCursor != cursor {
				if saveErr := s.store.saveCursor(ctx, "fail2ban-journal", nextCursor); saveErr != nil {
					degraded = true
				} else {
					cursor = nextCursor
				}
			}
			if degraded {
				s.updateSensor(SensorFail2Ban, "degraded", "Some Fail2Ban journal records were rejected or could not be stored.", nil, false)
			} else {
				s.updateSensor(SensorFail2Ban, "healthy", "Local Fail2Ban journal is readable.", nil, true)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func fail2BanServiceActive(ctx context.Context) bool {
	// An absent unit can still produce a successful, empty journalctl result.
	// Verify the producer itself before treating an empty journal as healthy.
	return exec.CommandContext(ctx, "/usr/bin/systemctl", "is-active", "--quiet", "fail2ban.service").Run() == nil
}

func fail2BanJournalArgs(cursor string) []string {
	args := []string{
		"--no-pager", "--quiet", "--output=json", "--show-cursor",
		"--output-fields=__CURSOR,__REALTIME_TIMESTAMP,MESSAGE",
		"--unit=fail2ban.service",
	}
	if cursor == "" {
		return append(args, "--lines=500")
	}
	return append(args, "--lines=+500", "--after-cursor="+cursor)
}

type journalRecord struct {
	Cursor            string `json:"__CURSOR"`
	RealtimeTimestamp string `json:"__REALTIME_TIMESTAMP"`
	Message           string `json:"MESSAGE"`
}

func (s *Service) processJournalOutput(ctx context.Context, output []byte, currentCursor string) (string, bool) {
	safeCursor := currentCursor
	degraded := false
	scanner := bufio.NewScanner(bytes.NewReader(output))
	scanner.Buffer(make([]byte, 64<<10), s.cfg.MaxLineBytes)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "-- cursor: ") {
			continue
		}
		var record journalRecord
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			degraded = true
			continue
		}
		recordCursor := sanitizeJournalCursor(record.Cursor)
		if recordCursor == "" {
			degraded = true
			continue
		}
		observedAt, ok := parseJournalTimestamp(record.RealtimeTimestamp)
		if !ok {
			degraded = true
			safeCursor = recordCursor
			continue
		}
		event, accepted, parseErr := parseFail2BanLine(record.Message, observedAt)
		if parseErr != nil {
			degraded = true
			safeCursor = recordCursor
			continue
		}
		if !accepted {
			safeCursor = recordCursor
			continue
		}
		event.ObservedAt = observedAt
		if err := s.ingest(ctx, event); err != nil {
			var permanent *permanentIngestError
			if errors.As(err, &permanent) {
				degraded = true
				safeCursor = recordCursor
				continue
			}
			return safeCursor, true
		}
		safeCursor = recordCursor
	}
	if scanner.Err() != nil {
		degraded = true
	}
	return safeCursor, degraded
}

func sanitizeJournalCursor(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 512 {
		return ""
	}
	for _, r := range value {
		if !(r == ';' || r == '_' || r == '-' || r == '=' || r == ':' || (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z')) {
			return ""
		}
	}
	return value
}

func parseJournalTimestamp(value string) (time.Time, bool) {
	if unixMicros, err := strconv.ParseInt(value, 10, 64); err == nil {
		return time.UnixMicro(unixMicros).UTC(), true
	}
	return time.Time{}, false
}
