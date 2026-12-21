package ports

// Logger пишет структурированные логи.
type Logger interface {

	// Debug пишет лог уровня DEBUG.
	Debug(msg string, keysAndValues ...any)

	// Info пишет лог уровня INFO.
	Info(msg string, keysAndValues ...any)

	// Warn пишет лог уровня WARN.
	Warn(msg string, keysAndValues ...any)

	// Error пишет лог уровня ERROR.
	Error(msg string, keysAndValues ...any)

	// Scope создаёт новый логгер с дополнительными ключами и значениями.
	Scope(keysAndValues ...any) Logger
}
