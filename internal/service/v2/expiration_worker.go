package v2

import (
	"context"
	"log/slog"
	"time"
)

func (s *Service) RunExpirationWorker(ctx context.Context, interval time.Duration, logger *slog.Logger) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.ExpireOrders(ctx); err != nil {
				logger.ErrorContext(ctx, "expire orders", "error", err)
			}
		}
	}
}
