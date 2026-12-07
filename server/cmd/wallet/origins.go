package main

import (
	"fmt"
	"net"
	"strconv"
)

// localOrigins permits only explicit loopback aliases at the listener's actual
// port. Vite's exact port is opt-in; no wildcard hosts, schemes or ports.
func localOrigins(address string, dev bool, devPort int) ([]string, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		return nil, fmt.Errorf("expected concrete loopback listener")
	}
	out := []string{"http://" + net.JoinHostPort(host, port), "http://" + net.JoinHostPort("localhost", port)}
	if dev {
		if devPort < 1 || devPort > 65535 {
			return nil, fmt.Errorf("invalid Vite port")
		}
		for _, alias := range []string{"127.0.0.1", "localhost"} {
			out = append(out, "http://"+net.JoinHostPort(alias, strconv.Itoa(devPort)))
		}
	}
	return out, nil
}
