package events

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"thesisloom/internal/paths"
)

type Event struct {
	ID        int64          `json:"id"`
	Project   string         `json:"project"`
	Type      string         `json:"type"`
	Agent     string         `json:"agent,omitempty"`
	TaskID    string         `json:"task_id,omitempty"`
	Message   string         `json:"message,omitempty"`
	Data      map[string]any `json:"data,omitempty"`
	Timestamp string         `json:"timestamp"`
}

type subscriber struct {
	project string
	ch      chan Event
}

type Bus struct {
	mu      sync.RWMutex
	subs    map[int64]*subscriber
	history map[string][]Event
	nextID  atomic.Int64
	subSeq  atomic.Int64
	maxHist int
}

func NewBus() *Bus {
	return &Bus{
		subs:    make(map[int64]*subscriber),
		history: make(map[string][]Event),
		maxHist: 200,
	}
}

func (b *Bus) Publish(ev Event) Event {
	if ev.ID == 0 {
		ev.ID = b.nextID.Add(1)
	}
	if strings.TrimSpace(ev.Timestamp) == "" {
		ev.Timestamp = time.Now().Format("2006-01-02T15:04:05.000Z07:00")
	}
	proj := strings.TrimSpace(ev.Project)
	if proj == "" {
		proj = "default"
	}
	ev.Project = proj

	b.mu.Lock()
	buf := append(b.history[proj], ev)
	if len(buf) > b.maxHist {
		buf = buf[len(buf)-b.maxHist:]
	}
	b.history[proj] = buf
	var targets []chan Event
	for _, s := range b.subs {
		if s.project == "" || s.project == "*" || s.project == proj {
			targets = append(targets, s.ch)
		}
	}
	b.mu.Unlock()

	for _, ch := range targets {
		select {
		case ch <- ev:
		default:
		}
	}
	if ev.Type != "chat_delta" && ev.Type != "worker_delta" {
		b.appendJSONL(proj, ev)
	}
	return ev
}

func (b *Bus) appendJSONL(proj string, ev Event) {
	dir := filepath.Join(paths.ProjectsDir(), paths.SafeProjectName(proj))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	line, err := json.Marshal(ev)
	if err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "v3_events.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	_, _ = f.Write(append(line, '\n'))
	_ = f.Close()
}

func (b *Bus) Subscribe(project string) (<-chan Event, []Event, func()) {
	proj := strings.TrimSpace(project)
	if proj == "" {
		proj = "default"
	}
	id := b.subSeq.Add(1)
	ch := make(chan Event, 128)

	b.mu.Lock()
	b.subs[id] = &subscriber{project: proj, ch: ch}
	hist := make([]Event, len(b.history[proj]))
	copy(hist, b.history[proj])
	b.mu.Unlock()

	cancel := func() {
		b.mu.Lock()
		delete(b.subs, id)
		b.mu.Unlock()
	}
	return ch, hist, cancel
}

func (b *Bus) ServeSSE(w http.ResponseWriter, r *http.Request, project string) {
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	rc := http.NewResponseController(w)
	ch, replay, cancel := b.Subscribe(project)
	defer cancel()

	_, _ = fmt.Fprintf(w, "event: connected\ndata: {\"project\":%q}\n\n", project)
	_ = rc.Flush()

	for _, ev := range replay {
		raw, err := json.Marshal(ev)
		if err != nil {
			continue
		}
		_, _ = fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", ev.ID, ev.Type, raw)
	}
	_ = rc.Flush()

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case ev := <-ch:
			raw, err := json.Marshal(ev)
			if err != nil {
				continue
			}
			_, _ = fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", ev.ID, ev.Type, raw)
			_ = rc.Flush()
		case <-ticker.C:
			_, _ = fmt.Fprint(w, ": heartbeat\n\n")
			_ = rc.Flush()
		}
	}
}
