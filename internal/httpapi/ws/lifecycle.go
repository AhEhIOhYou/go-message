package wshttp

import "context"

func (h *Handler) begin() bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.stopping || h.appCtx.Err() != nil {
		return false
	}

	h.active.Add(1)
	return true
}

func (h *Handler) Shutdown(ctx context.Context) error {
	h.mu.Lock()

	if !h.stopping {
		h.stopping = true
		h.stop()

		go func() {
			h.active.Wait()
			close(h.done)
		}()
	}

	h.mu.Unlock()

	select {
	case <-h.done:
		return nil

	case <-ctx.Done():
		return ctx.Err()
	}
}
