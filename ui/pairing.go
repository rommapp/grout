package ui

import (
	"context"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/constants"
	goqr "github.com/piglig/go-qr"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/auth"
)

const (
	maxPairingQRSize = 320
	qrQuietZone      = 4
)

func (s *screens) pairing(input any) (any, error) {
	name := s.deviceName(outcomeOf(input))
	started := process(s.ctx, localize("login_validating_connection", "Validating connection..."), gaba.ProcessMessageOptions{},
		func(ctx context.Context) (grout.PairPending, error) {
			return s.g.PairStart(ctx, name)
		})
	if !started.done || s.cancelledCall(started.err) {
		return Outcome{Kind: OutcomeCancelled, DeviceName: name}, nil
	}
	if started.err != nil {
		return s.pairingFailed(started.err, name)
	}

	size := pairingQRSize(gaba.GetWindow().GetHeight())
	qr, err := qrPNG(started.value.VerificationURL, size)
	if err != nil {
		gaba.GetLogger().Warn("unable to draw the pairing QR code", "error", err)
	}
	message := localize("device_pairing_instructions", "Scan the QR Code to Pair") + "\n" +
		localizeWith("device_pairing_code", "Code: {{.Code}}", map[string]any{"Code": started.value.UserCode})
	wait := process(s.ctx, message, gaba.ProcessMessageOptions{
		CancelButton: icons.VirtualButtonB,
		ImageBytes:   qr,
		ImageWidth:   int32(size),
		ImageHeight:  int32(size),
	}, s.g.PairWait)
	result := wait.value
	if wait.err == nil && result.Outcome == auth.OutcomeApproved {
		return s.pairingApproved(result.DeviceID, name)
	}
	if !wait.done || s.cancelledCall(wait.err) {
		return Outcome{Kind: OutcomeCancelled, DeviceName: name}, nil
	}
	if wait.err != nil {
		return s.pairingFailed(wait.err, name)
	}
	switch result.Outcome {
	case auth.OutcomeDenied:
		notify(localize("login_error_pairing_denied", "Pairing was denied on the server."))
	case auth.OutcomeExpired:
		notify(localize("login_error_pairing_expired", "The pairing request expired.\nPlease try again."))
	default:
		notify(unexpectedMessage())
	}
	return Outcome{Kind: OutcomeFailed, DeviceName: name}, nil
}

func (s *screens) pairingApproved(deviceID, name string) (any, error) {
	res := runSignIn(s, func(ctx context.Context) (OutcomeKind, error) {
		return s.finishSignIn(ctx, deviceID, name)
	})
	if out, done, err := s.signInResult(res, name); done {
		return out, err
	}
	return Outcome{Kind: OutcomeFailed, DeviceName: name}, nil
}

func (s *screens) pairingFailed(err error, name string) (any, error) {
	if s.stopped() {
		return nil, err
	}
	gaba.GetLogger().Error("pairing failed", "error", err)
	notify(signInFailureMessage(err, s.hostURL()))
	return Outcome{Kind: OutcomeFailed, DeviceName: name}, nil
}

func pairingQRSize(screenHeight int32) int {
	return min(maxPairingQRSize, int(screenHeight)/2)
}

func qrPNG(content string, size int) ([]byte, error) {
	qr, err := goqr.EncodeText(content, goqr.Medium)
	if err != nil {
		return nil, err
	}
	scale := max(1, size/(qr.Size()+2*qrQuietZone))
	return qr.ToPNGBytes(goqr.NewQrCodeImgConfig(scale, qrQuietZone))
}
