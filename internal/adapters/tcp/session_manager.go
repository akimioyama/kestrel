package tcp

import (
	"context"
	"errors"
	"kestrel/internal/core/broker/models/messages/responses"
	"kestrel/internal/core/broker/models/topics"
	"kestrel/internal/core/broker/ports"
	"sync"
)

// ErrManagerClosed о том, что менеджер сессий уже закрыт.
var ErrManagerClosed = errors.New("Session manager closed")

// ErrSessionNotFound о том, что сессия не найдена.
var ErrSessionNotFound = errors.New("Session not found")

// SessionManager - управляющий сессиями.
type SessionManager struct {
	sessions             map[SessionID]*Session
	topicSubscribers     map[topics.TopicID]map[SessionID]*Session
	sessionSubscriptions map[SessionID]map[topics.TopicID]bool
	isClosed             bool
	mu                   sync.RWMutex
	logger               ports.Logger
}

// NewSessionManager создаёт новый SessionManager.
func NewSessionManager(logger ports.Logger) *SessionManager {
	return &SessionManager{
		sessions:             make(map[SessionID]*Session),
		topicSubscribers:     make(map[topics.TopicID]map[SessionID]*Session),
		sessionSubscriptions: make(map[SessionID]map[topics.TopicID]bool),
		logger:               logger,
	}
}

// AddSession добавляет сессию.
func (manager *SessionManager) AddSession(session *Session) {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	scopeLogger := manager.logger.Scope("sessionID", session.ID())

	if manager.isClosed {
		scopeLogger.Debug("Session manager is closed, rejecting session")
		session.Close()
		return
	}

	scopeLogger.Debug("Adding new session")
	manager.sessions[session.ID()] = session
	go manager.runCleaner(session)

	session.Run()
}

// SubscribeSessionOnTopic добавляет подписку сессии на топик.
func (manager *SessionManager) SubscribeSessionOnTopic(sessionID SessionID, topicID topics.TopicID) error { // [todo] сделать снос топиков ещё отдельным методом?
	manager.mu.Lock()
	defer manager.mu.Unlock()

	scopeLogger := manager.logger.Scope("sessionID", sessionID)

	if manager.isClosed {
		scopeLogger.Debug("Session manager is closed, rejecting subscription")
		return ErrManagerClosed
	}

	session, ok := manager.sessions[sessionID]

	if !ok {
		scopeLogger.Debug("Session not found for subscription")
		return ErrSessionNotFound // case: пока отрабатывал хендлер сессия разорвалась
	}

	sessionSubscriptions, ok := manager.sessionSubscriptions[sessionID]
	if !ok {
		sessionSubscriptions = make(map[topics.TopicID]bool)
		manager.sessionSubscriptions[sessionID] = sessionSubscriptions
	}
	sessionSubscriptions[topicID] = true
	scopeLogger.Debug("Session subscribed on topic", "topicID", topicID)

	topicSubscribers, ok := manager.topicSubscribers[topicID]
	if !ok {
		topicSubscribers = make(map[SessionID]*Session)
		manager.topicSubscribers[topicID] = topicSubscribers
	}
	topicSubscribers[sessionID] = session

	scopeLogger.Debug("Session subscribed to topic", "topicID", topicID)
	return nil
}

// Delivery доставляет сообщения топика всем подписанным сессиям.
// Логгер берётся из ctx, чтобы в логах доставки было видно, какой запрос её вызвал (correlationID и т.п.).
func (manager *SessionManager) Delivery(ctx context.Context, topicSource topics.TopicID, response responses.Response) { // remark: порядок сообщений в конкретном топике должен гарантироваться вызывающим. Например, с помощью map[TopicID]chan Responses
	logger := ports.LoggerFrom(ctx).Scope("topicID", topicSource)

	manager.mu.RLock()
	defer manager.mu.RUnlock()

	for _, session := range manager.topicSubscribers[topicSource] {
		logger.Debug("Delivering message to subscriber", "subscriberID", session.ID())
		session.Write(response)
	}
}

// CloseAll закрывает все текущие и будущие сессии.
func (manager *SessionManager) CloseAll() {
	manager.mu.Lock()
	defer manager.mu.Unlock()

	manager.isClosed = true
	manager.logger.Info("Closing all sessions", "count", len(manager.sessions))

	for _, session := range manager.sessions {
		session.Close() // каждая сессия сама залогирует своё закрытие
	}
}

func (manager *SessionManager) runCleaner(session *Session) {
	<-session.Done()
	sessionID := session.ID()
	manager.logger.Debug("Cleaning up session", "sessionID", sessionID)

	manager.mu.Lock()

	delete(manager.sessions, sessionID)
	for topic := range manager.sessionSubscriptions[sessionID] {
		delete(manager.topicSubscribers[topic], sessionID)
	}
	delete(manager.sessionSubscriptions, sessionID)

	manager.mu.Unlock()
}
