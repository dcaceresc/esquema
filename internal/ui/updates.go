package ui

import (
	"sync"
	"time"

	"github.com/gdamore/tcell/v2"
)

type uiUpdate struct {
	apply func()
	done  chan bool
}

type uiUpdates struct {
	mu      sync.Mutex
	screen  tcell.Screen
	wake    *tcell.EventKey
	pending []uiUpdate
	redraw  bool
	retry   *time.Timer
	stopped bool
}

func (q *uiUpdates) attach(screen tcell.Screen) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.screen == nil && !q.stopped {
		q.screen = screen
		q.notifyLocked()
	}
}

func (q *uiUpdates) enqueue(update uiUpdate) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.stopped {
		if update.done != nil {
			update.done <- false
		}
		return
	}
	idle := len(q.pending) == 0 && !q.redraw
	if update.apply == nil {
		q.redraw = true
	} else {
		q.pending = append(q.pending, update)
	}
	if idle {
		q.notifyLocked()
	}
}

// La tecla privada despierta el bucle de tview sin bloquear ni simular entrada
// del usuario. El reintento cubre una cola llena o un pegado todavía en curso.
// El llamador tiene el mutex de la cola.
func (q *uiUpdates) notifyLocked() {
	if q.screen == nil || q.stopped || (len(q.pending) == 0 && !q.redraw) {
		return
	}
	_ = q.screen.PostEvent(q.wake)
	if q.retry == nil {
		q.retry = time.AfterFunc(25*time.Millisecond, func() {
			q.mu.Lock()
			defer q.mu.Unlock()
			q.retry = nil
			q.notifyLocked()
		})
	}
}

func (q *uiUpdates) drain() {
	q.mu.Lock()
	pending := q.pending
	q.pending = nil
	q.redraw = false
	q.mu.Unlock()
	for _, update := range pending {
		update.apply()
		if update.done != nil {
			update.done <- true
		}
	}
}

func (q *uiUpdates) stop() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.stopped = true
	q.screen = nil
	if q.retry != nil {
		q.retry.Stop()
		q.retry = nil
	}
	for _, update := range q.pending {
		if update.done != nil {
			update.done <- false
		}
	}
	q.pending = nil
}
