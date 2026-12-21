package logging

import (
	"kestrel/internal/core/broker/ports"

	"go.uber.org/zap"
)

// ZapLogger является адаптером для логирования с использованием библиотеки zap.
type ZapLogger struct {
	sugar *zap.SugaredLogger
}

// Проверка соответствия интерфейсу ports.Logger.
var _ ports.Logger = (*ZapLogger)(nil)

// NewZapLogger создает новый экземпляр ZapLogger.
func NewZapLogger(logger *zap.Logger) *ZapLogger {
	// AddCallerSkip(1): пропускаем методы этой обёртки, чтобы в логе был файл:строка
	// того, кто вызвал Info/Debug/..., а не zap_logger.go.
	return &ZapLogger{sugar: logger.WithOptions(zap.AddCallerSkip(1)).Sugar()}
}

// Debug пишет отладочное сообщение с ключами и значениями.
func (l *ZapLogger) Debug(msg string, keysAndValues ...any) {
	l.sugar.Debugw(msg, keysAndValues...)
}

// Info пишет информационное сообщение с ключами и значениями.
func (l *ZapLogger) Info(msg string, keysAndValues ...any) {
	l.sugar.Infow(msg, keysAndValues...)
}

// Warn пишет предупреждающее сообщение с ключами и значениями.
func (l *ZapLogger) Warn(msg string, keysAndValues ...any) {
	l.sugar.Warnw(msg, keysAndValues...)
}

// Error пишет сообщение об ошибке с ключами и значениями.
func (l *ZapLogger) Error(msg string, keysAndValues ...any) {
	l.sugar.Errorw(msg, keysAndValues...)
}

// Scope возвращает новый логгер, который добавляет keysAndValues в каждую запись. Исходный логгер не меняется.
func (l *ZapLogger) Scope(keysAndValues ...any) ports.Logger {
	scopedLogger := l.sugar.With(keysAndValues...)
	return &ZapLogger{sugar: scopedLogger}
}
