//go:build linux || darwin || freebsd

package main

import (
	"errors"
	"net"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A fresh Unix connection from the same OS account can reclaim ownership
// after the previous client exits, without writing any credential to disk.
func TestRoomOwnerRecoversFromUnixAccount(t *testing.T) {
	s := newServer()
	listener, err := net.Listen("unix", filepath.Join(t.TempDir(), "room.sock"))
	if errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
		t.Skipf("Unix socket creation unavailable in this sandbox: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	join := func(hello Packet) *wireClient {
		t.Helper()
		done := make(chan struct{})
		go func() {
			defer close(done)
			c, err := listener.Accept()
			if err == nil {
				s.handle(c)
			}
		}()
		conn, err := net.Dial("unix", listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		hello.Type = "hello"
		client, err := handshakeRoom(conn, hello)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_ = client.conn.Close()
			select {
			case <-done:
			case <-time.After(4 * time.Second):
				t.Error("handler did not stop")
			}
		})
		// Drain packets so server broadcasts and cleanup do not block.
		go func() {
			for {
				var p Packet
				if client.decoder.Decode(&p) != nil {
					return
				}
			}
		}()
		return client
	}
	owner := join(Packet{Room: "recover", RoomAction: "create", RoomSettings: &RoomSettings{Persistent: true}, User: User{Name: "First"}})
	if owner.initialPacket.RoomOwnerToken == "" {
		t.Fatal("creator not owner")
	}
	id := owner.initialPacket.RoomID
	_ = owner.conn.Close()
	waitRoomCondition(t, s, "recover", func(i *RoomInfo) bool { return i != nil && i.Online == 0 })
	again := join(Packet{Room: "recover", RoomAction: "join", RoomID: id, User: User{Name: "Different"}})
	if again.initialPacket.RoomOwnerToken == "" {
		t.Fatal("same Unix account could not recover ownership without capability")
	}
}
