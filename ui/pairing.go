package ui

import (
	"context"
	"errors"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
	goqr "github.com/piglig/go-qr"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/auth"
)

const (
	maxPairingQRSize = 320
	qrQuietZone      = 4
)

type pairStart struct {
	pending grout.PairPending
	err     error
}

func (s *screens) pairing(input any) (any, error) {
	name := s.deviceName(outcomeOf(input))
	started, err := gaba.ProcessMessage(localize("login_validating_connection", "Validating connection..."),
		gaba.ProcessMessageOptions{},
		func() (pairStart, error) {
			p, err := s.g.PairStart(s.ctx, name)
			return pairStart{pending: p, err: err}, nil
		})
	if err != nil {
		return nil, err
	}
	if started.err != nil {
		return s.pairingFailed(started.err, name)
	}

	size := pairingQRSize(gaba.GetWindow().GetHeight())
	qr, err := qrPNG(started.pending.VerificationURL, size)
	if err != nil {
		gaba.GetLogger().Warn("unable to draw the pairing QR code", "error", err)
	}

	waitCtx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	var result grout.PairResult
	var waitErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		result, waitErr = s.g.PairWait(waitCtx)
	}()
	message := localize("device_pairing_instructions", "Scan the QR Code to Pair") + "\n" +
		localizeWith("device_pairing_code", "Code: {{.Code}}", map[string]any{"Code": started.pending.UserCode})
	_, err = gaba.ProcessMessage(message, gaba.ProcessMessageOptions{
		ImageBytes:      qr,
		ImageWidth:      int32(size),
		ImageHeight:     int32(size),
		CancelButton:    constants.VirtualButtonB,
		FooterHelpItems: []gaba.FooterHelpItem{footerCancel()},
	}, func() (struct{}, error) {
		<-done
		return struct{}{}, nil
	})
	cancel()
	<-done
	userCancelled := errors.Is(err, gaba.ErrCancelled)
	if err != nil && !userCancelled {
		return nil, err
	}
	if waitErr == nil && result.Outcome == auth.OutcomeApproved {
		return Outcome{Kind: OutcomeSignedIn, DeviceName: name}, nil
	}
	if userCancelled {
		return Outcome{Kind: OutcomeCancelled, DeviceName: name}, nil
	}
	if waitErr != nil {
		return s.pairingFailed(waitErr, name)
	}
	switch result.Outcome {
	case auth.OutcomeDenied:
		showMessage(localize("login_error_pairing_denied", "Pairing was denied on the server."))
	case auth.OutcomeExpired:
		showMessage(localize("login_error_pairing_expired", "The pairing request expired.\nPlease try again."))
	default:
		showMessage(unexpectedMessage())
	}
	return Outcome{Kind: OutcomeFailed, DeviceName: name}, nil
}

func (s *screens) pairingFailed(err error, name string) (any, error) {
	if s.stopped() {
		return nil, err
	}
	if grout.CodeOf(err) == grout.CodeServerUnreachable {
		return Outcome{Kind: OutcomeUnreachable, Err: err, DeviceName: name}, nil
	}
	gaba.GetLogger().Error("pairing failed", "error", err)
	showMessage(unexpectedMessage())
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
