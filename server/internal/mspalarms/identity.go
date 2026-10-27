package mspalarms

import (
	"net"
	"strings"
)

func validMAC(value string) string {
	mac, err := net.ParseMAC(value)
	if err != nil || len(mac) != 6 {
		return ""
	}
	return strings.ToUpper(mac.String())
}
func validIP(value string) string {
	ip := net.ParseIP(value)
	if ip == nil {
		return ""
	}
	return ip.String()
}
