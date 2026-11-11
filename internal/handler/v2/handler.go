package v2

import (
	"log/slog"

	svc "github.com/beastixq/marketplace/internal/service/v2"
)

type Handler struct {
	service   *svc.Service
	logger    *slog.Logger
	validator *validator
}
