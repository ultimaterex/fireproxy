package fwapp

import (
	"context"
	"fireproxy/server/internal/dnsauthority"
)

func (s *Service) SetDDNSAuthorityResolver(r dnsauthority.Resolver) {
	s.mu.Lock()
	s.ddnsAuthority = r
	s.mu.Unlock()
}

// GetDDNSAuthority observes DNS authority responses for the fresh reported
// hostname only. It never issues an upstream update or arbitrary-hostname query.
func (s *Service) GetDDNSAuthority(ctx context.Context) (dnsauthority.View, error) {
	name, generation, err := s.readDNSObservationHostname(ctx)
	if err != nil {
		return dnsauthority.View{}, err
	}
	s.mu.Lock()
	resolver := s.ddnsAuthority
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return dnsauthority.View{}, ErrNotPaired
	}
	if resolver == nil {
		resolver = dnsauthority.SystemResolver{}
	}
	view, err := dnsauthority.Observe(ctx, name, resolver)
	if err != nil {
		return dnsauthority.View{}, ErrDDNSDNSObservationUnavailable
	}
	after, afterGeneration, err := s.readDNSObservationHostname(ctx)
	if err != nil {
		return dnsauthority.View{}, err
	}
	s.mu.Lock()
	changed = generation != s.pairGeneration
	s.mu.Unlock()
	if changed || generation != afterGeneration {
		return dnsauthority.View{}, ErrNotPaired
	}
	if name != after {
		return dnsauthority.View{}, ErrDDNSDNSObservationChanged
	}
	return view, nil
}
