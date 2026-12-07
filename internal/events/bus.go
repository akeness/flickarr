package events

import (
	"encoding/json"
	"sync"
	"time"
)

type Event struct {
	Type      string `json:"type"`
	Message   string `json:"message,omitempty"`
	Payload   any    `json:"payload,omitempty"`
	Timestamp int64  `json:"ts"`
}

type Bus struct {
	mu   sync.RWMutex
	subs map[chan []byte]struct{}
}

func NewBus() *Bus {
	return &Bus{subs: make(map[chan []byte]struct{})}
}

func (b *Bus) Subscribe() (chan []byte, func()) {
	ch := make(chan []byte, 32)
	b.mu.Lock()
	b.subs[ch] = struct{}{}
	b.mu.Unlock()
	return ch, func() {
		b.mu.Lock()
		if _, ok := b.subs[ch]; ok {
			delete(b.subs, ch)
			close(ch)
		}
		b.mu.Unlock()
	}
}

func (b *Bus) Publish(evType, msg string, payload any) {
	ev := Event{
		Type:      evType,
		Message:   msg,
		Payload:   payload,
		Timestamp: time.Now().UnixMilli(),
	}
	raw, err := json.Marshal(ev)
	if err != nil {
		return
	}
	b.mu.RLock()
	for ch := range b.subs {
		select {
		case ch <- raw:
		default:
		}
	}
	b.mu.RUnlock()
}

// JobProgress streams accurate determinate progress & ETA over SSE ("job_progress").
type JobProgress struct {
	Job        string `json:"job"`
	Label      string `json:"label"`
	Done       int    `json:"done"`
	Total      int    `json:"total"`
	Percent    int    `json:"percent"`
	Detail     string `json:"detail,omitempty"`
	ETASeconds int    `json:"etaSeconds"` // -1 when indeterminate/unknown
	ElapsedMs  int64  `json:"elapsedMs"`
	Finished   bool   `json:"finished"`
}

// ProgressTracker throttles SSE progress emissions (~8/sec) while computing accurate % and ETA.
type ProgressTracker struct {
	bus       *Bus
	job       string
	label     string
	startedAt time.Time
	lastSent  time.Time
}

func NewProgressTracker(bus *Bus, job, label string) *ProgressTracker {
	return &ProgressTracker{
		bus:       bus,
		job:       job,
		label:     label,
		startedAt: time.Now(),
	}
}

func (p *ProgressTracker) Update(done, total int, detail string) {
	if p == nil || p.bus == nil {
		return
	}
	now := time.Now()
	if done > 0 && (total <= 0 || done < total) && !p.lastSent.IsZero() && now.Sub(p.lastSent) < 120*time.Millisecond {
		return
	}
	p.emit(done, total, detail, false)
}

func (p *ProgressTracker) SetLabel(label string) {
	if p != nil && label != "" {
		p.label = label
	}
}

func (p *ProgressTracker) Finish(done, total int, detail string) {
	if p == nil || p.bus == nil {
		return
	}
	if total > 0 && done < total {
		done = total
	}
	p.emit(done, total, detail, true)
}

func (p *ProgressTracker) emit(done, total int, detail string, finished bool) {
	now := time.Now()
	p.lastSent = now
	elapsed := now.Sub(p.startedAt)
	pct := 0
	eta := -1
	if total > 0 {
		pct = (done * 100) / total
		if pct > 100 {
			pct = 100
		}
		if finished || done >= total {
			pct = 100
			eta = 0
		} else if done > 0 && elapsed > 0 {
			rem := float64(total-done) * (elapsed.Seconds() / float64(done))
			eta = int(rem + 0.5)
			if eta < 1 {
				eta = 1
			}
		}
	} else if finished {
		pct = 100
		eta = 0
	}
	p.bus.Publish("job_progress", p.label, JobProgress{
		Job:        p.job,
		Label:      p.label,
		Done:       done,
		Total:      total,
		Percent:    pct,
		Detail:     detail,
		ETASeconds: eta,
		ElapsedMs:  elapsed.Milliseconds(),
		Finished:   finished,
	})
}
