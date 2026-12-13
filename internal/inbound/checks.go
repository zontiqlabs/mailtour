package inbound

import (
	"fmt"
	"strings"

	"github.com/emersion/go-msgauth/authres"

	"github.com/zontiqlabs/tourgarden/internal/extract"
)

// receiverID is the authserv-id of the mail receiver's Authentication-Results header.
const receiverID = "mx.cloudflare.net"

// check returns why an email must not be read, or "" if it may be. It trusts only the topmost
// Authentication-Results header, the one the mail receiver prepends: any lower one may have been
// written by the sender. isAllowed reports whether a mailbox is one of the tenant's allowed senders.
func check(h header, isAllowed func(mailbox string) (bool, error)) (string, error) {
	const noResults = "no authentication results from the mail receiver"
	if len(h.authResults) == 0 {
		return noResults, nil
	}
	id, results, err := authres.Parse(h.authResults[0])
	if err != nil || !strings.EqualFold(id, receiverID) {
		return noResults, nil
	}

	// Who forwarded the email: SPF for the envelope sender, not for the HELO name.
	var spf *authres.SPFResult
	for _, r := range results {
		if r, ok := r.(*authres.SPFResult); ok && r.From != "" {
			spf = r
			break
		}
	}
	if spf == nil {
		return "no SPF result for the envelope sender", nil
	}
	mailFrom := unquote(spf.From)
	if spf.Value != authres.ResultPass {
		return fmt.Sprintf("SPF did not pass for %s (%s)", mailFrom, spf.Value), nil
	}
	mailbox := senderMailbox(mailFrom)
	allowed := false
	if mailbox != "" {
		if allowed, err = isAllowed(mailbox); err != nil {
			return "", err
		}
	}
	if !allowed {
		return fmt.Sprintf("forwarded by %s, which is not an allowed sender", mailFrom), nil
	}

	// A booking platform's email must be signed by that platform.
	domains := extract.PlatformDomains(h.from)
	if domains == nil {
		return "", nil
	}
	for _, r := range results {
		if r, ok := r.(*authres.DKIMResult); ok && r.Value == authres.ResultPass && underAny(dkimDomain(r), domains) {
			return "", nil
		}
	}
	return "not signed (DKIM) by " + strings.Join(domains, " or "), nil
}

// senderMailbox returns the mailbox of an envelope sender in lower case, without a "+…" part in
// its local part: Gmail forwards as "jane+caf_=…@gmail.com", Microsoft 365 as
// "jane+SRS=…@example.com". It returns "" if the address has no "@".
func senderMailbox(addr string) string {
	addr = strings.ToLower(strings.TrimSpace(addr))
	addr = strings.TrimSuffix(strings.TrimPrefix(addr, "<"), ">")
	at := strings.LastIndexByte(addr, '@')
	if at <= 0 || at == len(addr)-1 {
		return ""
	}
	local, _, _ := strings.Cut(addr[:at], "+")
	if local == "" {
		return ""
	}
	return local + addr[at:]
}

// dkimDomain returns the signing domain of a DKIM result: header.d, or the domain of header.i.
func dkimDomain(r *authres.DKIMResult) string {
	d := unquote(r.Domain)
	if d == "" {
		_, d, _ = strings.Cut(unquote(r.Identifier), "@")
	}
	return strings.ToLower(strings.TrimSpace(d))
}

// unquote removes the quotes of a quoted property value such as smtp.mailfrom="a@b".
func unquote(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		return v[1 : len(v)-1]
	}
	return v
}

// underAny reports whether domain is one of domains or a subdomain of one.
func underAny(domain string, domains []string) bool {
	if domain == "" {
		return false
	}
	for _, d := range domains {
		if domain == d || strings.HasSuffix(domain, "."+d) {
			return true
		}
	}
	return false
}
