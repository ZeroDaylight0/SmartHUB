package main

import (
	"context"
	"net"
	"strings"
	"sync/atomic"
	"time"
)

// useDNS points name lookups at the given servers ("1.1.1.1,192.168.1.1").
// Android has no /etc/resolv.conf, so the app passes the phone's DNS servers here.
func useDNS(list string) {
	var servers []string
	for _, s := range strings.Split(list, ",") {
		if s = strings.TrimSpace(s); s != "" {
			if _, _, err := net.SplitHostPort(s); err != nil {
				s = net.JoinHostPort(s, "53")
			}
			servers = append(servers, s)
		}
	}
	if len(servers) == 0 {
		return
	}
	var next atomic.Uint32
	net.DefaultResolver = &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			d := net.Dialer{Timeout: 3 * time.Second}
			var err error
			for range servers {
				s := servers[int(next.Add(1))%len(servers)]
				var c net.Conn
				if c, err = d.DialContext(ctx, network, s); err == nil {
					return c, nil
				}
			}
			return nil, err
		},
	}
}
