package apperr

import "log/slog"

func Log(logger *slog.Logger, operation string, err error, attributes ...any) {
	description := Describe(err)
	fields := []any{
		"operation", operation,
		"code", description.Code,
		"field", description.Field,
		"reason", description.Message,
	}
	fields = append(fields, attributes...)
	if description.Kind == Internal {
		logger.Error("operation failed", append(fields, "error", err)...)
		return
	}
	if description.Kind == Unavailable {
		logger.Warn("operation unavailable", fields...)
		return
	}
	logger.Info("operation rejected", fields...)
}
