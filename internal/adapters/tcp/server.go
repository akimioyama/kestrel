package tcp

import (
	"net"

	"kestrel/internal/core/broker/ports"
)

// Server - обработчик подключений.
type Server struct {
	listener           net.Listener
	decoder            Decoder
	encoder            Encoder
	mapper             Mapper
	handler            Handler
	sessionIDGenerator IDGenerator
	sessionManager     *SessionManager
	logger             ports.Logger
}

// NewServer создаёт новый NewServer.
func NewServer(
	listener net.Listener,
	decoder Decoder,
	encoder Encoder,
	mapper Mapper,
	handler Handler,
	sessionIDGenerator IDGenerator,
	sessionManager *SessionManager,
	logger ports.Logger,
) Server {
	return Server{
		listener:           listener,
		decoder:            decoder,
		encoder:            encoder,
		mapper:             mapper,
		handler:            handler,
		sessionIDGenerator: sessionIDGenerator,
		sessionManager:     sessionManager,
		logger:             logger,
	}
}

// Run слушает и обрабатывает подключения.
func (server *Server) Run() error {
	server.logger.Info("Server started", "address", server.listener.Addr().String())

	for {
		conn, err := server.listener.Accept()
		if err != nil {
			server.logger.Info("Failed to accept connection")
			return err
		}

		go server.runSession(conn)
	}
}

// Stop останавливает работу Server.
func (server *Server) Stop() error {
	err := server.listener.Close()
	server.sessionManager.CloseAll()

	server.logger.Info("Server stopped")
	return err
}

func (server *Server) runSession(conn net.Conn) {
	sessionID := SessionID(server.sessionIDGenerator.NextID())

	// Все логи сессии будут содержать sessionID и адрес клиента.
	sessionLogger := server.logger.Scope(
		"sessionID", sessionID,
		"remoteAddr", conn.RemoteAddr().String())

	sessionLogger.Info("Connection accepted")
	session := NewSession(sessionID, server.decoder, server.encoder, server.mapper, server.handler, conn, sessionLogger)
	server.sessionManager.AddSession(session)
}
