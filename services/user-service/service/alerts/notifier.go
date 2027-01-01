package alerts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/6dainas/6DAiNAS-OS/pkg/platform"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"go.uber.org/zap"
)

// Channel is a way to send alerts.
type Channel string

const (
	ChannelWebhook Channel = "webhook"
	ChannelEmail   Channel = "email"
)

var channels = []Channel{ChannelWebhook, ChannelEmail}

const (
	settingsFile = "alerts.json"
	stateFile    = "alerts-state.json"
	// maxProblems bounds what is remembered and queued per channel.
	maxProblems = 500
)

// retryDelays are the waits after each failed attempt. After the last one
// the alert is given up, until a service reports the problem again.
var retryDelays = []time.Duration{30 * time.Second, 2 * time.Minute, 10 * time.Minute, 30 * time.Minute}

// Status is how sending through one channel went last.
type Status struct {
	LastSentAt  *time.Time `json:"last_sent_at"`
	LastError   string     `json:"last_error"`
	LastErrorAt *time.Time `json:"last_error_at"`
}

// mark remembers that a problem was sent, and how severe it was.
type mark struct {
	Severity Severity  `json:"severity"`
	At       time.Time `json:"at"`
}

type channelState struct {
	Status
	Sent map[string]mark `json:"sent"`
}

type job struct {
	alert    Alert
	attempts int
	next     time.Time
}

// Notifier sends alerts. Each channel has its own queue, so a mail server
// that hangs doesn't hold up the webhook.
type Notifier struct {
	dir string

	mu       sync.Mutex
	settings Settings
	state    map[Channel]*channelState
	pending  map[Channel]map[string]*job
	wake     map[Channel]chan struct{}
}

// New loads the settings and the delivery state kept in dir. An unreadable
// file is reported, and the notifier works without it.
func New(dir string) (*Notifier, error) {
	n := &Notifier{
		dir:      dir,
		settings: defaultSettings(),
		state:    map[Channel]*channelState{},
		pending:  map[Channel]map[string]*job{},
		wake:     map[Channel]chan struct{}{},
	}
	settings := defaultSettings()
	settingsErr := readJSON(filepath.Join(dir, settingsFile), &settings)
	if settingsErr == nil {
		n.settings = settings
	}
	state := map[Channel]*channelState{}
	stateErr := readJSON(filepath.Join(dir, stateFile), &state)
	for _, ch := range channels {
		n.state[ch] = &channelState{}
		if stateErr == nil && state[ch] != nil {
			n.state[ch] = state[ch]
		}
		if n.state[ch].Sent == nil {
			n.state[ch].Sent = map[string]mark{}
		}
		n.pending[ch] = map[string]*job{}
		n.wake[ch] = make(chan struct{}, 1)
	}
	return n, errors.Join(settingsErr, stateErr)
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil {
		err = json.Unmarshal(b, v)
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	return nil
}

func (n *Notifier) write(name string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return platform.WriteFileAtomic(filepath.Join(n.dir, name), b, 0o600)
}

// Settings returns the settings without the SMTP password, and whether one
// is saved.
func (n *Notifier) Settings() (s Settings, passwordSet bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	s = n.settings
	passwordSet = s.Email.Password != ""
	s.Email.Password = ""
	return s, passwordSet
}

// Status returns how sending went last, per channel.
func (n *Notifier) Status() map[Channel]Status {
	n.mu.Lock()
	defer n.mu.Unlock()
	status := map[Channel]Status{}
	for _, ch := range channels {
		status[ch] = n.state[ch].Status
	}
	return status
}

// ErrNotSaved wraps a failure to write the settings file, as opposed to
// settings that are not valid.
var ErrNotSaved = errors.New("the settings could not be saved")

// Update validates and saves new settings. An empty password keeps the
// saved one.
func (n *Notifier) Update(s Settings) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	merged, err := s.merge(n.settings)
	if err != nil {
		return err
	}
	if err := n.write(settingsFile, merged); err != nil {
		return fmt.Errorf("%w: %w", ErrNotSaved, err)
	}
	old := n.settings
	n.settings = merged

	// Whoever reads the new destination has not seen the open problems, and
	// an error of the old one says nothing about it.
	if old.Webhook.URL != merged.Webhook.URL {
		n.forget(ChannelWebhook)
	}
	if !old.Email.sameAccount(merged.Email) || fmt.Sprint(old.Email.To) != fmt.Sprint(merged.Email.To) {
		n.forget(ChannelEmail)
	}
	n.saveState()
	n.signal()
	return nil
}

func (n *Notifier) forget(ch Channel) {
	n.state[ch] = &channelState{Sent: map[string]mark{}}
}

func (n *Notifier) saveState() {
	if err := n.write(stateFile, n.state); err != nil {
		logger.Error("failed to save the alert delivery state", zap.Error(err))
	}
}

func (n *Notifier) signal() {
	for _, ch := range channels {
		select {
		case n.wake[ch] <- struct{}{}:
		default:
		}
	}
}

// SendTest sends a test message through ch with the saved settings, whether
// or not the channel is turned on, and returns what went wrong.
func (n *Notifier) SendTest(ctx context.Context, ch Channel) error {
	n.mu.Lock()
	settings := n.settings
	n.mu.Unlock()
	err := settings.send(ctx, ch, Alert{
		Key:      "test",
		Severity: test,
		Title:    "Test alert",
		Message:  "This is a test from your NAS. Alerts sent this way will reach you here.",
		Time:     time.Now(),
	})
	if ctx.Err() != nil {
		return err // the browser left: this says nothing about the channel
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.record(ch, err)
	n.saveState()
	return err
}

// record updates the status shown in the settings.
func (n *Notifier) record(ch Channel, err error) {
	now := time.Now()
	status := &n.state[ch].Status
	if err != nil {
		status.LastError, status.LastErrorAt = oneLine(err.Error(), 500), &now
		return
	}
	*status = Status{LastSentAt: &now}
}

// Handle queues an alert. It never blocks.
func (n *Notifier) Handle(a Alert) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, ch := range channels {
		queue := n.pending[ch]
		if queued, ok := queue[a.Key]; ok && queued.alert.Severity == a.Severity {
			continue // already waiting, maybe for a retry
		} else if !ok && len(queue) >= maxProblems {
			logger.Error("too many alerts are waiting, dropping one", zap.String("channel", string(ch)), zap.String("alert", a.Key))
			continue
		}
		// The newest state of a problem replaces one that is still waiting.
		queue[a.Key] = &job{alert: a}
	}
	n.signal()
}

// needed decides whether a has to be sent, given what was sent before.
func (n *Notifier) needed(ch Channel, a Alert) bool {
	sent, known := n.state[ch].Sent[a.Key]
	switch a.Severity {
	case Resolved:
		return known
	case Warning:
		// Without warnings, a critical problem that eases stays marked as
		// critical, so one that goes back and forth is sent once.
		return n.settings.IncludeWarnings && (!known || sent.Severity != Warning)
	default:
		return !known || sent.Severity != a.Severity
	}
}

// next returns the job of ch that is due first, and how long until then
// (forever when the queue is empty).
func (n *Notifier) next(ch Channel) (key string, j *job, settings Settings, wait time.Duration) {
	n.mu.Lock()
	defer n.mu.Unlock()
	queue := n.pending[ch]
	for k, candidate := range queue {
		if !n.settings.enabled(ch) || !n.needed(ch, candidate.alert) {
			delete(queue, k)
			continue
		}
		if j == nil || candidate.next.Before(j.next) {
			key, j = k, candidate
		}
	}
	if j == nil {
		return "", nil, Settings{}, time.Hour
	}
	return key, j, n.settings, time.Until(j.next)
}

// finish records the outcome of sending j.
func (n *Notifier) finish(ch Channel, key string, j *job, err error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	queue, state := n.pending[ch], n.state[ch]
	n.record(ch, err)

	done := err == nil
	if err != nil {
		j.attempts++
		if j.attempts <= len(retryDelays) {
			j.next = time.Now().Add(retryDelays[j.attempts-1])
		} else {
			done = true
		}
		logger.Error("failed to send an alert", zap.String("channel", string(ch)), zap.String("alert", key),
			zap.Int("attempt", j.attempts), zap.Bool("given_up", done), zap.Error(err))
	}
	if done {
		if j.alert.Severity == Resolved {
			// Also when it could not be sent: the next time the problem
			// comes up it is a new one.
			delete(state.Sent, key)
		} else if err == nil {
			state.Sent[key] = mark{Severity: j.alert.Severity, At: time.Now()}
			n.dropOldest(ch)
		}
		// Unless a newer state of the problem took its place meanwhile.
		if queue[key] == j {
			delete(queue, key)
		}
	}
	n.saveState()
}

func (n *Notifier) dropOldest(ch Channel) {
	sent := n.state[ch].Sent
	if len(sent) <= maxProblems {
		return
	}
	oldest := ""
	for key, m := range sent {
		if oldest == "" || m.At.Before(sent[oldest].At) {
			oldest = key
		}
	}
	delete(sent, oldest)
}

// Run sends queued alerts until ctx ends.
func (n *Notifier) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for _, ch := range channels {
		wg.Add(1)
		go func() {
			defer wg.Done()
			n.runChannel(ctx, ch)
		}()
	}
	wg.Wait()
}

func (n *Notifier) runChannel(ctx context.Context, ch Channel) {
	for ctx.Err() == nil {
		key, j, settings, wait := n.next(ch)
		if j != nil && wait <= 0 {
			err := settings.send(ctx, ch, j.alert)
			if ctx.Err() != nil {
				return // stopping: the service reports the problem again
			}
			n.finish(ch, key, j, err)
			continue
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
		case <-n.wake[ch]:
		case <-t.C:
		}
		t.Stop()
	}
}
