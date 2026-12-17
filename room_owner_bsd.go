//go:build darwin || freebsd

package main

import (
	"golang.org/x/sys/unix"
	"net"
)

func roomPeerUID(conn net.Conn) (uint32, bool) {
	c, ok := conn.(*net.UnixConn)
	if !ok {
		return 0, false
	}
	raw, err := c.SyscallConn()
	if err != nil {
		return 0, false
	}
	var cred *unix.Xucred
	var credErr error
	if err = raw.Control(func(fd uintptr) { cred, credErr = unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED) }); err != nil || credErr != nil || cred == nil {
		return 0, false
	}
	return cred.Uid, true
}
