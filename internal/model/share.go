package model

// ShareColumn describes one column exposed by a shared dataset.
type ShareColumn struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Nullable bool   `json:"nullable"`
}

// ShareDatasetSelection chooses a table or view to include in a share.
type ShareDatasetSelection struct {
	Catalog string `json:"catalog,omitempty"`
	Schema  string `json:"schema"`
	Name    string `json:"name"`
}

// ShareDatasetCandidate describes a table or view available for sharing from a
// report run or workspace snapshot.
type ShareDatasetCandidate struct {
	Catalog string        `json:"catalog"`
	Schema  string        `json:"schema"`
	Name    string        `json:"name"`
	Type    string        `json:"type"`
	Columns []ShareColumn `json:"columns"`
}

// ShareSourceInfo describes the report and data snapshot from which a share can
// be created, together with its available datasets.
type ShareSourceInfo struct {
	RunID            string                  `json:"runId"`
	ReportFile       string                  `json:"reportFile"`
	ReportRenderedAt string                  `json:"reportRenderedAt"`
	DataSnapshotAt   string                  `json:"dataSnapshotAt"`
	CurrentCatalog   string                  `json:"currentCatalog"`
	Datasets         []ShareDatasetCandidate `json:"datasets"`
}

// ShareDataset is a materialized table or view exposed through a share.
type ShareDataset struct {
	ID      string        `json:"id"`
	Label   string        `json:"label"`
	Catalog string        `json:"catalog,omitempty"`
	Schema  string        `json:"schema"`
	Name    string        `json:"name"`
	Columns []ShareColumn `json:"columns"`
}

// ShareQuery is a saved read-only query exposed to share recipients with
// declared parameters and a row limit.
type ShareQuery struct {
	ID          string               `json:"id"`
	Name        string               `json:"name"`
	Description string               `json:"description"`
	Parameters  []QueryPageParameter `json:"parameters"`
	MaxRows     int                  `json:"maxRows"`
}

// ShareRecipient describes one recipient link, including its expiry, network
// restrictions, revocation state, and whether its access link is recoverable.
type ShareRecipient struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	CreatedAt    string   `json:"createdAt"`
	ExpiresAt    string   `json:"expiresAt,omitempty"`
	RevokedAt    string   `json:"revokedAt,omitempty"`
	AllowedCIDRs []string `json:"allowedCidrs"`
	Status       string   `json:"status"`
	Recoverable  bool     `json:"recoverable"`
}

// Share is a persisted read-only sharing configuration for a report run or
// workspace snapshot, including its exposed datasets, queries, and recipient
// links.
type Share struct {
	ID                string           `json:"id"`
	Name              string           `json:"name"`
	RunID             string           `json:"runId"`
	ReportFile        string           `json:"reportFile"`
	ReportRenderedAt  string           `json:"reportRenderedAt"`
	Disabled          bool             `json:"disabled"`
	PasswordProtected bool             `json:"passwordProtected"`
	Datasets          []ShareDataset   `json:"datasets"`
	Queries           []ShareQuery     `json:"queries"`
	Recipients        []ShareRecipient `json:"recipients"`
	CreatedAt         string           `json:"createdAt"`
	UpdatedAt         string           `json:"updatedAt"`
	DataUpdatedAt     string           `json:"dataUpdatedAt"`
}

// ShareInterface describes a local network interface available for binding the
// sharing server.
type ShareInterface struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	Label   string `json:"label"`
}

// ShareState reports the live sharing server configuration, bound address,
// interfaces, recent error, and configured shares.
type ShareState struct {
	Running          bool             `json:"running"`
	DesiredRunning   bool             `json:"desiredRunning"`
	KeepAwake        bool             `json:"keepAwake"`
	SleepPrevented   bool             `json:"sleepPrevented"`
	PowerError       string           `json:"powerError"`
	BindIP           string           `json:"bindIp"`
	Port             int              `json:"port"`
	BaseURL          string           `json:"baseUrl"`
	InterfaceAddress string           `json:"interfaceAddress"`
	StartedAt        string           `json:"startedAt"`
	LastError        string           `json:"lastError"`
	QueryTimeoutSecs int              `json:"queryTimeoutSecs"`
	Interfaces       []ShareInterface `json:"interfaces"`
	Shares           []Share          `json:"shares"`
}

// ShareServiceStartRequest selects the network interface and port used to start
// the local sharing server.
type ShareServiceStartRequest struct {
	InterfaceAddress string `json:"interfaceAddress"`
	Port             int    `json:"port"`
}

// SaveShareRequest creates or updates a share and optionally sets its password.
type SaveShareRequest struct {
	ID              string                  `json:"id"`
	Name            string                  `json:"name"`
	RunID           string                  `json:"runId"`
	PasswordEnabled bool                    `json:"passwordEnabled"`
	Password        string                  `json:"password,omitempty"`
	Datasets        []ShareDatasetSelection `json:"datasets"`
	QueryIDs        []string                `json:"queryIds"`
}

// AddShareRecipientRequest creates a personal access link for a share.
type AddShareRecipientRequest struct {
	ShareID      string   `json:"shareId"`
	Name         string   `json:"name"`
	ExpiresAt    string   `json:"expiresAt"`
	AllowedCIDRs []string `json:"allowedCidrs"`
}

// ShareRecipientLink contains a recipient's personal share URL and access
// restrictions.
type ShareRecipientLink struct {
	ShareID      string   `json:"shareId"`
	RecipientID  string   `json:"recipientId"`
	Name         string   `json:"name"`
	URL          string   `json:"url"`
	ExpiresAt    string   `json:"expiresAt,omitempty"`
	AllowedCIDRs []string `json:"allowedCidrs"`
}

// RevokeShareRecipientRequest identifies a recipient link to revoke.
type RevokeShareRecipientRequest struct {
	ShareID     string `json:"shareId"`
	RecipientID string `json:"recipientId"`
}

// DeleteShareRequest identifies a share to remove.
type DeleteShareRequest struct {
	ShareID string `json:"shareId"`
}
