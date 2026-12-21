package ports

import "context"

// loggerKey — ключ логгера в context.Context.
type loggerKey struct{}

// WithLogger возвращает копию ctx, в которой лежит logger.
func WithLogger(ctx context.Context, logger Logger) context.Context {
	return context.WithValue(ctx, loggerKey{}, logger)
}

// LoggerFrom достаёт логгер из ctx.
// Если логгера в ctx нет, возвращает логгер, который ничего не пишет, — чтобы вызывающему не нужно было проверять на nil.
func LoggerFrom(ctx context.Context) Logger {
	if logger, ok := ctx.Value(loggerKey{}).(Logger); ok {
		return logger
	}

	return nopLogger{}
}

// nopLogger ничего не пишет.
type nopLogger struct{}

func (nopLogger) Debug(string, ...any) {}
func (nopLogger) Info(string, ...any)  {}
func (nopLogger) Warn(string, ...any)  {}
func (nopLogger) Error(string, ...any) {}

func (logger nopLogger) Scope(...any) Logger { return logger }
