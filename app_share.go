package main

import (
	"context"
	"errors"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/model"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func (a *App) bindShareEvents() {
	if a.shares == nil || a.ctx == nil {
		return
	}
	ctx := a.ctx
	a.shares.SetStateListener(func(state model.ShareState) {
		runtime.EventsEmit(ctx, "share:stateChanged", state)
	})
}

func (a *App) shareContext(timeout time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(a.operationContext(), timeout)
}

// GetShareState returns the current LAN share service status, active address,
// and configured shares.
func (a *App) GetShareState() (model.ShareState, error) {
	if a.shares == nil {
		return model.ShareState{}, a.shareInitializationError()
	}
	return a.shares.State(), nil
}

// StartShareService starts the LAN share listener on the requested interface
// and port and returns the resulting service state.
func (a *App) StartShareService(request model.ShareServiceStartRequest) (model.ShareState, error) {
	if a.shares == nil {
		return model.ShareState{}, a.shareInitializationError()
	}
	return a.shares.Start(a.operationContext(), request)
}

// StopShareService stops the LAN share listener with a short shutdown timeout
// and returns the resulting service state.
func (a *App) StopShareService() (model.ShareState, error) {
	if a.shares == nil {
		return model.ShareState{}, a.shareInitializationError()
	}
	ctx, cancel := a.shareContext(4 * time.Second)
	defer cancel()
	if err := a.shares.Stop(ctx); err != nil {
		return a.shares.State(), err
	}
	return a.shares.State(), nil
}

// SetShareKeepAwake persists whether the active LAN share should prevent
// automatic idle system sleep.
func (a *App) SetShareKeepAwake(enabled bool) (model.ShareState, error) {
	if a.shares == nil {
		return model.ShareState{}, a.shareInitializationError()
	}
	return a.shares.SetKeepAwake(enabled)
}

// InspectShareSource examines a completed report run and returns the datasets
// and query pages that can be selected for sharing. Inspection has a
// 30-second timeout.
func (a *App) InspectShareSource(runID string) (model.ShareSourceInfo, error) {
	if a.shares == nil {
		return model.ShareSourceInfo{}, a.shareInitializationError()
	}
	ctx, cancel := a.shareContext(30 * time.Second)
	defer cancel()
	return a.shares.InspectShareSource(ctx, runID)
}

// InspectWorkspaceShareSource examines the active workspace and returns the
// datasets and query pages available for sharing. Inspection has a 30-second
// timeout.
func (a *App) InspectWorkspaceShareSource() (model.ShareSourceInfo, error) {
	if a.shares == nil {
		return model.ShareSourceInfo{}, a.shareInitializationError()
	}
	ctx, cancel := a.shareContext(30 * time.Second)
	defer cancel()
	return a.shares.InspectWorkspaceShareSource(ctx)
}

// SaveShare creates or updates a share definition and prepares its isolated
// read-only data snapshot. Snapshot preparation has a two-minute timeout.
func (a *App) SaveShare(request model.SaveShareRequest) (model.Share, error) {
	if a.shares == nil {
		return model.Share{}, a.shareInitializationError()
	}
	ctx, cancel := a.shareContext(2 * time.Minute)
	defer cancel()
	return a.shares.SaveShare(ctx, request)
}

// RefreshShareData rebuilds a share's isolated data snapshot from its current
// source with a two-minute timeout.
func (a *App) RefreshShareData(shareID string) (model.Share, error) {
	if a.shares == nil {
		return model.Share{}, a.shareInitializationError()
	}
	ctx, cancel := a.shareContext(2 * time.Minute)
	defer cancel()
	return a.shares.RefreshShareData(ctx, shareID)
}

// DeleteShare removes a share definition and its generated snapshot artifacts.
func (a *App) DeleteShare(shareID string) error {
	if a.shares == nil {
		return a.shareInitializationError()
	}
	return a.shares.DeleteShare(shareID)
}

// AddShareRecipient creates a recipient-specific access link with independent
// expiration and revocation state.
func (a *App) AddShareRecipient(request model.AddShareRecipientRequest) (model.ShareRecipientLink, error) {
	if a.shares == nil {
		return model.ShareRecipientLink{}, a.shareInitializationError()
	}
	return a.shares.AddRecipient(request)
}

// GetShareRecipientLink returns the access URL and metadata for a share
// recipient.
func (a *App) GetShareRecipientLink(shareID, recipientID string) (model.ShareRecipientLink, error) {
	if a.shares == nil {
		return model.ShareRecipientLink{}, a.shareInitializationError()
	}
	return a.shares.GetRecipientLink(shareID, recipientID)
}

// RotateShareRecipientToken replaces a recipient's access token, invalidating
// the previous link while preserving the recipient record.
func (a *App) RotateShareRecipientToken(shareID, recipientID string) (model.ShareRecipientLink, error) {
	if a.shares == nil {
		return model.ShareRecipientLink{}, a.shareInitializationError()
	}
	return a.shares.RotateRecipientToken(shareID, recipientID)
}

// DeleteShareRecipient removes an inactive recipient record. Active links must
// be revoked before their recipient record can be deleted.
func (a *App) DeleteShareRecipient(shareID, recipientID string) error {
	if a.shares == nil {
		return a.shareInitializationError()
	}
	return a.shares.DeleteRecipient(shareID, recipientID)
}

// DeleteInactiveShareRecipients removes recipients whose access links are no
// longer active and returns the number removed.
func (a *App) DeleteInactiveShareRecipients(shareID string) (int, error) {
	if a.shares == nil {
		return 0, a.shareInitializationError()
	}
	return a.shares.DeleteInactiveRecipients(shareID)
}

// RestoreShareRecipient restores a revoked recipient link when its expiration
// time has not passed. Expired links cannot be restored.
func (a *App) RestoreShareRecipient(shareID, recipientID string) error {
	if a.shares == nil {
		return a.shareInitializationError()
	}
	return a.shares.RestoreRecipient(shareID, recipientID)
}

// RevokeShareRecipient disables a recipient's access without deleting its
// record.
func (a *App) RevokeShareRecipient(request model.RevokeShareRecipientRequest) error {
	if a.shares == nil {
		return a.shareInitializationError()
	}
	return a.shares.RevokeRecipient(request)
}

// SetShareEnabled enables or disables access to a share while retaining its
// definition, snapshot, and recipients.
func (a *App) SetShareEnabled(shareID string, enabled bool) error {
	if a.shares == nil {
		return a.shareInitializationError()
	}
	return a.shares.SetShareEnabled(shareID, enabled)
}

func (a *App) shareInitializationError() error {
	if a.initErr != nil {
		return a.initErr
	}
	return errors.New("分享服务尚未初始化")
}
