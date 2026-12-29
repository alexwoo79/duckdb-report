package share

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/model"
)

const stateVersion = 2

type persistedState struct {
	Version  int               `json:"version"`
	Settings serviceSettings   `json:"settings"`
	Shares   []*persistedShare `json:"shares"`
}

type serviceSettings struct {
	InterfaceAddress string `json:"interfaceAddress"`
	InterfaceName    string `json:"interfaceName,omitempty"`
	Port             int    `json:"port"`
	DesiredRunning   bool   `json:"desiredRunning,omitempty"`
	KeepAwake        bool   `json:"keepAwake"`
}

type persistedShare struct {
	ID               string                 `json:"id"`
	Name             string                 `json:"name"`
	RunID            string                 `json:"runId"`
	ReportFile       string                 `json:"reportFile"`
	ReportRenderedAt string                 `json:"reportRenderedAt,omitempty"`
	Disabled         bool                   `json:"disabled,omitempty"`
	PasswordHash     string                 `json:"passwordHash,omitempty"`
	PasswordRevision string                 `json:"passwordRevision,omitempty"`
	Datasets         []model.ShareDataset   `json:"datasets"`
	Queries          []persistedShareQuery  `json:"queries,omitempty"`
	SourceSnapshots  []persistedShareSource `json:"sourceSnapshots,omitempty"`
	Grants           []persistedGrant       `json:"grants"`
	CreatedAt        string                 `json:"createdAt"`
	UpdatedAt        string                 `json:"updatedAt"`
	DataUpdatedAt    string                 `json:"dataUpdatedAt"`
}

type persistedShareQuery struct {
	ID          string                     `json:"id"`
	Name        string                     `json:"name"`
	Description string                     `json:"description"`
	SQL         string                     `json:"sql"`
	Parameters  []model.QueryPageParameter `json:"parameters"`
	MaxRows     int                        `json:"maxRows"`
}

type persistedShareSource struct {
	Catalog string `json:"catalog"`
	File    string `json:"file"`
}

type persistedGrant struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	TokenHash    string   `json:"tokenHash"`
	TokenSealed  string   `json:"tokenSealed,omitempty"`
	CreatedAt    string   `json:"createdAt"`
	ExpiresAt    string   `json:"expiresAt,omitempty"`
	RevokedAt    string   `json:"revokedAt,omitempty"`
	AllowedCIDRs []string `json:"allowedCidrs"`
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (m *Manager) loadStateLocked() error {
	m.statePath = filepath.Join(m.shareRoot, "shares.json")
	m.dataRoot = filepath.Join(m.shareRoot, "data")
	m.settings = serviceSettings{Port: defaultPort, KeepAwake: true}
	data, err := os.ReadFile(m.statePath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read share settings: %w", err)
	}
	var state persistedState
	if err := json.Unmarshal(data, &state); err != nil {
		return fmt.Errorf("decode share settings: %w", err)
	}
	if state.Version > stateVersion {
		return fmt.Errorf("share settings version %d is newer than supported version %d", state.Version, stateVersion)
	}
	if state.Version < 2 {
		state.Settings.KeepAwake = true
	}
	if state.Settings.Port == 0 {
		state.Settings.Port = defaultPort
	}
	m.settings = state.Settings
	m.shares = make(map[string]*persistedShare, len(state.Shares))
	for _, record := range state.Shares {
		if record == nil || !safeIDPattern(record.ID) {
			continue
		}
		normalizeShareRecord(record)
		m.shares[record.ID] = record
	}
	return nil
}

func normalizeShareRecord(record *persistedShare) {
	if record.Datasets == nil {
		record.Datasets = []model.ShareDataset{}
	}
	if record.Queries == nil {
		record.Queries = []persistedShareQuery{}
	}
	if record.SourceSnapshots == nil {
		record.SourceSnapshots = []persistedShareSource{}
	}
	if record.Grants == nil {
		record.Grants = []persistedGrant{}
	}
	for index := range record.Grants {
		if record.Grants[index].AllowedCIDRs == nil {
			record.Grants[index].AllowedCIDRs = []string{}
		}
	}
}

func (m *Manager) persistLocked() error {
	if err := os.MkdirAll(m.shareRoot, 0o700); err != nil {
		return fmt.Errorf("create share settings directory: %w", err)
	}
	ids := make([]string, 0, len(m.shares))
	for id := range m.shares {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	shares := make([]*persistedShare, 0, len(ids))
	for _, id := range ids {
		shares = append(shares, m.shares[id])
	}
	state := persistedState{
		Version:  stateVersion,
		Settings: m.settings,
		Shares:   shares,
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("encode share settings: %w", err)
	}
	temporary := m.statePath + ".tmp"
	if err := os.WriteFile(temporary, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("write temporary share settings: %w", err)
	}
	if err := os.Rename(temporary, m.statePath); err != nil {
		return fmt.Errorf("replace share settings: %w", err)
	}
	return nil
}

func (m *Manager) shareViewLocked(record *persistedShare) model.Share {
	recipients := make([]model.ShareRecipient, 0, len(record.Grants))
	for _, grant := range record.Grants {
		allowed := append([]string{}, grant.AllowedCIDRs...)
		recipients = append(recipients, model.ShareRecipient{
			ID:           grant.ID,
			Name:         grant.Name,
			CreatedAt:    grant.CreatedAt,
			ExpiresAt:    grant.ExpiresAt,
			RevokedAt:    grant.RevokedAt,
			AllowedCIDRs: allowed,
			Status:       grantStatus(grant, time.Now()),
			Recoverable:  strings.TrimSpace(grant.TokenSealed) != "",
		})
	}
	datasets := make([]model.ShareDataset, 0, len(record.Datasets))
	for _, dataset := range record.Datasets {
		columns := append([]model.ShareColumn{}, dataset.Columns...)
		datasets = append(datasets, model.ShareDataset{
			ID:      dataset.ID,
			Label:   dataset.Label,
			Catalog: dataset.Catalog,
			Schema:  dataset.Schema,
			Name:    dataset.Name,
			Columns: columns,
		})
	}
	queries := make([]model.ShareQuery, 0, len(record.Queries))
	for _, query := range record.Queries {
		parameters := append([]model.QueryPageParameter{}, query.Parameters...)
		queries = append(queries, model.ShareQuery{
			ID:          query.ID,
			Name:        query.Name,
			Description: query.Description,
			Parameters:  parameters,
			MaxRows:     query.MaxRows,
		})
	}
	return model.Share{
		ID:                record.ID,
		Name:              record.Name,
		RunID:             record.RunID,
		ReportFile:        record.ReportFile,
		ReportRenderedAt:  m.shareReportRenderedAt(record),
		Disabled:          record.Disabled,
		PasswordProtected: strings.TrimSpace(record.PasswordHash) != "",
		Datasets:          datasets,
		Queries:           queries,
		Recipients:        recipients,
		CreatedAt:         record.CreatedAt,
		UpdatedAt:         record.UpdatedAt,
		DataUpdatedAt:     record.DataUpdatedAt,
	}
}

func (m *Manager) shareReportRenderedAt(record *persistedShare) string {
	if m.store != nil && strings.TrimSpace(record.RunID) != "" {
		runDir, err := m.store.RunDir(strings.TrimSpace(record.RunID))
		if err == nil {
			reportFile := strings.TrimSpace(record.ReportFile)
			if reportFile == "" {
				reportFile, _ = reportFileInRun(runDir)
			}
			if reportFile != "" {
				if renderedAt := fileModifiedAt(filepath.Join(runDir, reportFile)); renderedAt != "" {
					return renderedAt
				}
			}
		}
	}
	return strings.TrimSpace(record.ReportRenderedAt)
}

func grantStatus(grant persistedGrant, now time.Time) string {
	if strings.TrimSpace(grant.RevokedAt) != "" {
		return "revoked"
	}
	if expiresAt, ok := parseTimestamp(grant.ExpiresAt); ok && !now.Before(expiresAt) {
		return "expired"
	}
	return "active"
}

func grantActive(grant persistedGrant, now time.Time) bool {
	return grantStatus(grant, now) == "active"
}

func parseTimestamp(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, false
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, false
	}
	return parsed, true
}

func (m *Manager) cloneShareLocked(id string) (*persistedShare, bool) {
	record, ok := m.shares[id]
	if !ok {
		return nil, false
	}
	cloned := *record
	cloned.Datasets = append([]model.ShareDataset{}, record.Datasets...)
	cloned.Queries = append([]persistedShareQuery{}, record.Queries...)
	cloned.SourceSnapshots = append([]persistedShareSource{}, record.SourceSnapshots...)
	cloned.Grants = append([]persistedGrant{}, record.Grants...)
	return &cloned, true
}
