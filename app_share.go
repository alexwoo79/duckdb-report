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

func (a *App) GetShareState() (model.ShareState, error) {
	if a.shares == nil {
		return model.ShareState{}, a.shareInitializationError()
	}
	return a.shares.State(), nil
}

func (a *App) StartShareService(request model.ShareServiceStartRequest) (model.ShareState, error) {
	if a.shares == nil {
		return model.ShareState{}, a.shareInitializationError()
	}
	return a.shares.Start(a.operationContext(), request)
}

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

func (a *App) InspectShareSource(runID string) (model.ShareSourceInfo, error) {
	if a.shares == nil {
		return model.ShareSourceInfo{}, a.shareInitializationError()
	}
	ctx, cancel := a.shareContext(30 * time.Second)
	defer cancel()
	return a.shares.InspectShareSource(ctx, runID)
}

func (a *App) InspectWorkspaceShareSource() (model.ShareSourceInfo, error) {
	if a.shares == nil {
		return model.ShareSourceInfo{}, a.shareInitializationError()
	}
	ctx, cancel := a.shareContext(30 * time.Second)
	defer cancel()
	return a.shares.InspectWorkspaceShareSource(ctx)
}

func (a *App) SaveShare(request model.SaveShareRequest) (model.Share, error) {
	if a.shares == nil {
		return model.Share{}, a.shareInitializationError()
	}
	ctx, cancel := a.shareContext(2 * time.Minute)
	defer cancel()
	return a.shares.SaveShare(ctx, request)
}

func (a *App) RefreshShareData(shareID string) (model.Share, error) {
	if a.shares == nil {
		return model.Share{}, a.shareInitializationError()
	}
	ctx, cancel := a.shareContext(2 * time.Minute)
	defer cancel()
	return a.shares.RefreshShareData(ctx, shareID)
}

func (a *App) DeleteShare(shareID string) error {
	if a.shares == nil {
		return a.shareInitializationError()
	}
	return a.shares.DeleteShare(shareID)
}

func (a *App) AddShareRecipient(request model.AddShareRecipientRequest) (model.ShareRecipientLink, error) {
	if a.shares == nil {
		return model.ShareRecipientLink{}, a.shareInitializationError()
	}
	return a.shares.AddRecipient(request)
}

func (a *App) GetShareRecipientLink(shareID, recipientID string) (model.ShareRecipientLink, error) {
	if a.shares == nil {
		return model.ShareRecipientLink{}, a.shareInitializationError()
	}
	return a.shares.GetRecipientLink(shareID, recipientID)
}

func (a *App) RotateShareRecipientToken(shareID, recipientID string) (model.ShareRecipientLink, error) {
	if a.shares == nil {
		return model.ShareRecipientLink{}, a.shareInitializationError()
	}
	return a.shares.RotateRecipientToken(shareID, recipientID)
}

func (a *App) DeleteShareRecipient(shareID, recipientID string) error {
	if a.shares == nil {
		return a.shareInitializationError()
	}
	return a.shares.DeleteRecipient(shareID, recipientID)
}

func (a *App) DeleteInactiveShareRecipients(shareID string) (int, error) {
	if a.shares == nil {
		return 0, a.shareInitializationError()
	}
	return a.shares.DeleteInactiveRecipients(shareID)
}

func (a *App) RestoreShareRecipient(shareID, recipientID string) error {
	if a.shares == nil {
		return a.shareInitializationError()
	}
	return a.shares.RestoreRecipient(shareID, recipientID)
}

func (a *App) RevokeShareRecipient(request model.RevokeShareRecipientRequest) error {
	if a.shares == nil {
		return a.shareInitializationError()
	}
	return a.shares.RevokeRecipient(request)
}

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
