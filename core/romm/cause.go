package romm

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"syscall"
)

type Cause string

const (
	CauseUnknown     Cause = "unknown"
	CauseNoNetwork   Cause = "no_network"
	CauseUnresolved  Cause = "unresolved"
	CauseRefused     Cause = "refused"
	CauseTimeout     Cause = "timeout"
	CauseCertificate Cause = "certificate"
	CauseNotRomm     Cause = "not_romm"
	CauseServerError Cause = "server_error"
	CauseForbidden   Cause = "forbidden"
)

var ErrNotRomm = errors.New("the address answered but is not RomM")

func Causes() []Cause {
	return []Cause{
		CauseUnknown,
		CauseNoNetwork,
		CauseUnresolved,
		CauseRefused,
		CauseTimeout,
		CauseCertificate,
		CauseNotRomm,
		CauseServerError,
		CauseForbidden,
	}
}

func CauseOf(err error) Cause {
	if err == nil {
		return CauseUnknown
	}
	if errors.Is(err, ErrNotRomm) {
		return CauseNotRomm
	}
	var se *StatusError
	if errors.As(err, &se) && se.Code >= 500 {
		return CauseServerError
	}
	if errors.As(err, &se) && se.Code == http.StatusForbidden {
		return CauseForbidden
	}
	var dns *net.DNSError
	if errors.As(err, &dns) {
		switch {
		case dns.IsNotFound:
			return CauseUnresolved
		case dns.IsTimeout:
			return CauseTimeout
		default:
			return CauseNoNetwork
		}
	}
	if isCertificateError(err) {
		return CauseCertificate
	}
	if errors.Is(err, syscall.ENETUNREACH) {
		return CauseNoNetwork
	}
	if errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.EHOSTUNREACH) {
		return CauseRefused
	}
	var ne net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()) {
		return CauseTimeout
	}
	return CauseUnknown
}

func isCertificateError(err error) bool {
	var unknownAuthority x509.UnknownAuthorityError
	var invalid x509.CertificateInvalidError
	var hostname x509.HostnameError
	var verification *tls.CertificateVerificationError
	return errors.As(err, &unknownAuthority) ||
		errors.As(err, &invalid) ||
		errors.As(err, &hostname) ||
		errors.As(err, &verification)
}
