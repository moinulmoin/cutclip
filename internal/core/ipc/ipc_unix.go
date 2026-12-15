//go:build !windows

package ipc

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"
)

type Server struct {
	sockPath string
	sockInfo os.FileInfo
	ln       net.Listener
}

func SocketPath(dataDir string) string {
	return filepath.Join(dataDir, "cutclip.sock")
}

// Listen creates a user-private (0600) Unix domain socket in dataDir for cutclip --mcp IPC.
// If another live CutClip instance is already listening on the socket, Listen returns ErrAlreadyListening
// without disturbing the active instance.
func Listen(dataDir string, handler Handler) (*Server, error) {
	sockPath := SocketPath(dataDir)

	if _, err := os.Stat(sockPath); err == nil {
		// Check whether an existing instance is actively listening before removing a stale socket.
		if probeConn, dialErr := net.DialTimeout("unix", sockPath, 300*time.Millisecond); dialErr == nil {
			_ = probeConn.Close()
			return nil, ErrAlreadyListening
		}
		_ = os.Remove(sockPath)
	}

	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(sockPath, 0o600); err != nil {
		_ = ln.Close()
		_ = os.Remove(sockPath)
		return nil, err
	}
	sockInfo, _ := os.Stat(sockPath)

	s := &Server{sockPath: sockPath, sockInfo: sockInfo, ln: ln}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go handleConn(conn, handler)
		}
	}()
	return s, nil
}

func (s *Server) Close() error {
	if s == nil {
		return nil
	}
	err := s.ln.Close()
	// Only remove the socket path if it still points to our bound socket inode.
	if s.sockInfo != nil {
		if curInfo, statErr := os.Stat(s.sockPath); statErr == nil && os.SameFile(s.sockInfo, curInfo) {
			_ = os.Remove(s.sockPath)
		}
	}
	return err
}

func handleConn(conn net.Conn, handler Handler) {
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))

	var req Request
	if err := json.NewDecoder(io.LimitReader(conn, maxRequestBytes)).Decode(&req); err != nil {
		_ = json.NewEncoder(conn).Encode(Response{OK: false, Message: "invalid IPC request"})
		return
	}
	_ = conn.SetReadDeadline(time.Time{})

	timeout := serverRequestTimeout(req.TimeoutMs)
	reqCtx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	// Cancel handler context promptly if the client closes the connection on timeout or abort.
	doneWatch := make(chan struct{})
	go func() {
		var buf [1]byte
		_, _ = conn.Read(buf[:])
		select {
		case <-doneWatch:
		default:
			cancel()
		}
	}()

	resp := handler(reqCtx, req)
	close(doneWatch)

	if reqCtx.Err() != nil {
		return
	}
	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_ = json.NewEncoder(conn).Encode(resp)
}

// Call sends a request to a running CutClip GUI instance over the private Unix domain socket.
func Call(ctx context.Context, dataDir string, req Request) (Response, error) {
	timeout := effectiveCallTimeout(ctx)
	req.TimeoutMs = int(timeout.Milliseconds())

	sockPath := SocketPath(dataDir)
	d := net.Dialer{Timeout: 3 * time.Second}
	conn, err := d.DialContext(ctx, "unix", sockPath)
	if err != nil {
		return Response{}, fmt.Errorf("CutClip GUI is not running: %w", err)
	}
	defer conn.Close()

	// Close connection immediately if caller's ctx is canceled so the server cancels in-flight work.
	stopCancel := context.AfterFunc(ctx, func() {
		_ = conn.Close()
	})
	defer stopCancel()

	// Give the server slightly more deadline margin than its internal timeout so it can return a clean response.
	_ = conn.SetDeadline(time.Now().Add(timeout + 2*time.Second))

	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return Response{}, err
	}
	var resp Response
	if err := json.NewDecoder(io.LimitReader(conn, maxRequestBytes)).Decode(&resp); err != nil {
		if ctx.Err() != nil {
			return Response{}, ctx.Err()
		}
		return Response{}, err
	}
	return resp, nil
}
