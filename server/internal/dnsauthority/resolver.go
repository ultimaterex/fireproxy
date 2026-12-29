package dnsauthority

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

type SystemResolver struct {
	// Dial overrides the fixed-address TCP transport for hermetic protocol tests.
	Dial func(context.Context, string, string) (net.Conn, error)
}

func (SystemResolver) LookupNS(ctx context.Context, name string) ([]*net.NS, error) {
	return net.DefaultResolver.LookupNS(ctx, name)
}
func (SystemResolver) LookupIP(ctx context.Context, network, name string) ([]net.IP, error) {
	return net.DefaultResolver.LookupIP(ctx, network, name)
}
func (r SystemResolver) Exchange(ctx context.Context, address netip.Addr, name string, typ dnsmessage.Type) (dnsmessage.Message, error) {
	var zero dnsmessage.Message
	qname, err := dnsmessage.NewName(name)
	if err != nil {
		return zero, err
	}
	var random [2]byte
	if _, err = rand.Read(random[:]); err != nil {
		return zero, err
	}
	id := binary.BigEndian.Uint16(random[:])
	request := dnsmessage.Message{Header: dnsmessage.Header{ID: id}, Questions: []dnsmessage.Question{{Name: qname, Type: typ, Class: dnsmessage.ClassINET}}}
	payload, err := request.Pack()
	if err != nil {
		return zero, err
	}
	dial := r.Dial
	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}
	conn, err := dial(ctx, "tcp", net.JoinHostPort(address.String(), "53"))
	if err != nil {
		return zero, err
	}
	defer conn.Close()
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(2 * time.Second)
	}
	if err = conn.SetDeadline(deadline); err != nil {
		return zero, err
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	packet := make([]byte, 2+len(payload))
	binary.BigEndian.PutUint16(packet, uint16(len(payload)))
	copy(packet[2:], payload)
	for len(packet) > 0 {
		n, e := conn.Write(packet)
		if e != nil {
			return zero, e
		}
		if n == 0 {
			return zero, io.ErrShortWrite
		}
		packet = packet[n:]
	}
	var length [2]byte
	if _, err = io.ReadFull(conn, length[:]); err != nil {
		return zero, err
	}
	size := int(binary.BigEndian.Uint16(length[:]))
	if size < 12 {
		return zero, errors.New("invalid DNS reply")
	}
	wire := make([]byte, size)
	if _, err = io.ReadFull(conn, wire); err != nil {
		return zero, err
	}
	if err = zero.Unpack(wire); err != nil {
		return dnsmessage.Message{}, errors.New("invalid DNS reply")
	}
	if zero.ID != id {
		return dnsmessage.Message{}, errors.New("unmatched DNS reply")
	}
	return zero, nil
}
