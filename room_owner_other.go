//go:build !linux && !darwin && !freebsd

package main

import "net"

func roomPeerUID(net.Conn) (uint32, bool) { return 0, false }
