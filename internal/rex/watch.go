//go:build darwin || linux || windows

package rex

import "time"

// 每条控制连接最多保留一个订阅。两次请求之间的变化也会保留，同一会话只记一次。
type sessionWatch struct {
	wake   chan struct{}
	dirty  map[string]struct{}
	fullAt time.Time
	busy   bool
}

const (
	reconcileEvery = 3 * time.Second
	mergeDelay     = 100 * time.Millisecond
)

func (s *Server) notify(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for w := range s.watches {
		// 窗口全部关闭时客户端暂停等待，避免已结束会话的编号无限累积。
		if len(w.dirty) > len(s.sessions) {
			clear(w.dirty)
			w.fullAt = time.Time{}
		}
		w.dirty[id] = struct{}{}
		select {
		case w.wake <- struct{}{}:
		default:
		}
	}
}

// 等待变化时不占用控制连接的读取循环，输入、调整尺寸等请求可以正常处理。
func (s *Server) watch(w *sessionWatch, done <-chan struct{}, id int64, reply func(Response)) {
	s.mu.Lock()
	fullAt := w.fullAt
	s.mu.Unlock()
	if wait := time.Until(fullAt); wait > 0 {
		select {
		case <-done:
			return
		case <-s.quit:
			return
		case <-time.After(wait):
		case <-w.wake:
			select {
			case <-done:
				return
			case <-s.quit:
				return
			case <-time.After(min(mergeDelay, time.Until(fullAt))):
			}
		}
	}
	s.mu.Lock()
	full := !time.Now().Before(w.fullAt)
	var sessions []*session
	if full {
		w.fullAt = time.Now().Add(reconcileEvery)
		for _, sid := range s.order {
			sessions = append(sessions, s.sessions[sid])
		}
	} else {
		for sid := range w.dirty {
			if ss := s.sessions[sid]; ss != nil {
				sessions = append(sessions, ss)
			}
		}
	}
	clear(w.dirty)
	select {
	case <-w.wake:
	default:
	}
	s.mu.Unlock()

	batch := SessionBatch{Full: full}
	for _, ss := range sessions {
		batch.Sessions = append(batch.Sessions, ss.info())
	}
	s.mu.Lock()
	w.busy = false
	s.mu.Unlock()
	reply(response(id, batch, nil))
}
