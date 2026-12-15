//go:build windows

package ipc

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type winDescriptor struct {
	Addr  string `json:"addr"`
	Token string `json:"token"`
}

type winEnvelope struct {
	Token   string  `json:"token"`
	Request Request `json:"request"`
}

type Server struct {
	descPath string
	token    string
	ln       net.Listener
}

func descriptorPath(dataDir string) string {
	return filepath.Join(dataDir, "ipc.json")
}

// SocketPath returns the IPC endpoint descriptor path on Windows (mirrors Unix SocketPath).
func SocketPath(dataDir string) string {
	return descriptorPath(dataDir)
}

// Listen starts a loopback TCP JSON IPC server authenticated by a random token stored
// with an explicit current-user-only Windows DACL in AppData.
// If another live CutClip instance is already listening, Listen returns ErrAlreadyListening.
func Listen(dataDir string, handler Handler) (*Server, error) {
	descPath := descriptorPath(dataDir)
	if existing, err := readDescriptor(descPath); err == nil && existing.Addr != "" {
		probeCtx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
		resp, callErr := callDescriptor(probeCtx, existing, Request{Method: "ping", TimeoutMs: 350})
		cancel()
		if callErr == nil && resp.OK {
			return nil, ErrAlreadyListening
		}
	}

	tokBytes := make([]byte, 24)
	if _, err := rand.Read(tokBytes); err != nil {
		return nil, err
	}
	token := hex.EncodeToString(tokBytes)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}

	raw, _ := json.Marshal(winDescriptor{Addr: ln.Addr().String(), Token: token})
	if err := writeOwnerOnlyFile(descPath, raw); err != nil {
		_ = ln.Close()
		return nil, err
	}

	s := &Server{descPath: descPath, token: token, ln: ln}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go handleWinConn(conn, token, handler)
		}
	}()
	return s, nil
}

func (s *Server) Close() error {
	if s == nil {
		return nil
	}
	err := s.ln.Close()
	// Only remove ipc.json if it still belongs to this instance.
	if existing, rErr := readDescriptor(s.descPath); rErr == nil && subtle.ConstantTimeCompare([]byte(existing.Token), []byte(s.token)) == 1 {
		_ = os.Remove(s.descPath)
	}
	return err
}

func handleWinConn(conn net.Conn, expectedToken string, handler Handler) {
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))

	var env winEnvelope
	if err := json.NewDecoder(io.LimitReader(conn, maxRequestBytes)).Decode(&env); err != nil {
		_ = json.NewEncoder(conn).Encode(Response{OK: false, Message: "invalid IPC request"})
		return
	}
	if subtle.ConstantTimeCompare([]byte(env.Token), []byte(expectedToken)) != 1 {
		_ = json.NewEncoder(conn).Encode(Response{OK: false, Message: "unauthorized"})
		return
	}
	_ = conn.SetReadDeadline(time.Time{})

	timeout := serverRequestTimeout(env.Request.TimeoutMs)
	reqCtx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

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

	resp := handler(reqCtx, env.Request)
	close(doneWatch)

	if reqCtx.Err() != nil {
		return
	}
	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_ = json.NewEncoder(conn).Encode(resp)
}

func Call(ctx context.Context, dataDir string, req Request) (Response, error) {
	desc, err := readDescriptor(descriptorPath(dataDir))
	if err != nil {
		return Response{}, fmt.Errorf("CutClip GUI is not running")
	}
	return callDescriptor(ctx, desc, req)
}

func readDescriptor(path string) (winDescriptor, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return winDescriptor{}, err
	}
	var desc winDescriptor
	if err := json.Unmarshal(raw, &desc); err != nil || desc.Addr == "" || desc.Token == "" {
		return winDescriptor{}, fmt.Errorf("invalid IPC descriptor")
	}
	return desc, nil
}

func callDescriptor(ctx context.Context, desc winDescriptor, req Request) (Response, error) {
	timeout := effectiveCallTimeout(ctx)
	req.TimeoutMs = int(timeout.Milliseconds())

	d := net.Dialer{Timeout: 3 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", desc.Addr)
	if err != nil {
		return Response{}, fmt.Errorf("CutClip GUI is not running: %w", err)
	}
	defer conn.Close()

	stopCancel := context.AfterFunc(ctx, func() {
		_ = conn.Close()
	})
	defer stopCancel()

	_ = conn.SetDeadline(time.Now().Add(timeout + 2*time.Second))

	if err := json.NewEncoder(conn).Encode(winEnvelope{Token: desc.Token, Request: req}); err != nil {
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

// writeOwnerOnlyFile creates/replaces path with a protected Windows DACL granting Full Access
// exclusively to the current user's SID (no inherited ACEs from parent directories).
func writeOwnerOnlyFile(path string, data []byte) error {
	tokUser, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return fmt.Errorf("failed to resolve current Windows user SID: %w", err)
	}
	sddl := fmt.Sprintf("D:P(A;;FA;;;%s)", tokUser.User.Sid.String())
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return fmt.Errorf("failed to build owner-only security descriptor: %w", err)
	}

	tmpPath := path + ".tmp"
	_ = os.Remove(tmpPath)

	sa := windows.SecurityAttributes{
		Length:             uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
		SecurityDescriptor: sd,
	}
	pathPtr, err := windows.UTF16PtrFromString(tmpPath)
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(
		pathPtr,
		windows.GENERIC_WRITE,
		0,
		&sa,
		windows.CREATE_ALWAYS,
		windows.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		return fmt.Errorf("failed to create private IPC descriptor: %w", err)
	}

	f := os.NewFile(uintptr(h), tmpPath)
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		_ = os.Remove(tmpPath)
		return writeErr
	}
	if closeErr != nil {
		_ = os.Remove(tmpPath)
		return closeErr
	}

	// Atomically move the already-ACL-protected temp file into place.
	srcPtr, err := windows.UTF16PtrFromString(tmpPath)
	if err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	dstPtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := windows.MoveFileEx(srcPtr, dstPtr, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("failed to publish private IPC descriptor: %w", err)
	}
	return nil
}
