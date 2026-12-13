package extract

import (
	"net/mail"
	"strings"
)

// platform is everything specific to one booking platform. Emails are forwarded to TourGarden
// automatically, so their From address is the platform's own and tells which platform sent them.
type platform struct {
	name    string   // stored on bookings, e.g. "viator"
	title   string   // in the prompt, e.g. "Viator"
	domains []string // sender domains; their subdomains count too
	notes   string   // rules for this platform's emails, added to the system prompt
}

var platforms = []platform{getYourGuide, viator, airbnb}

// platformOf finds the platform that sent an email. It also returns the sender's domain, so a
// rejection can name it.
func platformOf(from string) (platform, string, bool) {
	addr, err := mail.ParseAddress(from)
	if err != nil {
		return platform{}, "", false
	}
	_, domain, _ := strings.Cut(strings.ToLower(addr.Address), "@")
	for _, p := range platforms {
		for _, d := range p.domains {
			if domain == d || strings.HasSuffix(domain, "."+d) {
				return p, domain, true
			}
		}
	}
	return platform{}, domain, false
}

// PlatformDomains returns the domains of the platform that the From header names, or nil if it
// is not a supported platform's address.
func PlatformDomains(from string) []string {
	p, _, ok := platformOf(from)
	if !ok {
		return nil
	}
	return p.domains
}
