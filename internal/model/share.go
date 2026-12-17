package model

type ShareColumn struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Nullable bool   `json:"nullable"`
}

type ShareDatasetSelection struct {
	Schema string `json:"schema"`
	Name   string `json:"name"`
}

type ShareDatasetCandidate struct {
	Schema  string        `json:"schema"`
	Name    string        `json:"name"`
	Type    string        `json:"type"`
	Columns []ShareColumn `json:"columns"`
}

type ShareSourceInfo struct {
	RunID            string                  `json:"runId"`
	ReportFile       string                  `json:"reportFile"`
	ReportRenderedAt string                  `json:"reportRenderedAt"`
	DataSnapshotAt   string                  `json:"dataSnapshotAt"`
	Datasets         []ShareDatasetCandidate `json:"datasets"`
}

type ShareDataset struct {
	ID      string        `json:"id"`
	Label   string        `json:"label"`
	Schema  string        `json:"schema"`
	Name    string        `json:"name"`
	Columns []ShareColumn `json:"columns"`
}

type ShareQuery struct {
	ID          string               `json:"id"`
	Name        string               `json:"name"`
	Description string               `json:"description"`
	Parameters  []QueryPageParameter `json:"parameters"`
	MaxRows     int                  `json:"maxRows"`
}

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

type ShareInterface struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	Label   string `json:"label"`
}

type ShareState struct {
	Running          bool             `json:"running"`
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

type ShareServiceStartRequest struct {
	InterfaceAddress string `json:"interfaceAddress"`
	Port             int    `json:"port"`
}

type SaveShareRequest struct {
	ID              string                  `json:"id"`
	Name            string                  `json:"name"`
	RunID           string                  `json:"runId"`
	PasswordEnabled bool                    `json:"passwordEnabled"`
	Password        string                  `json:"password,omitempty"`
	Datasets        []ShareDatasetSelection `json:"datasets"`
	QueryIDs        []string                `json:"queryIds"`
}

type AddShareRecipientRequest struct {
	ShareID      string   `json:"shareId"`
	Name         string   `json:"name"`
	ExpiresAt    string   `json:"expiresAt"`
	AllowedCIDRs []string `json:"allowedCidrs"`
}

type ShareRecipientLink struct {
	ShareID      string   `json:"shareId"`
	RecipientID  string   `json:"recipientId"`
	Name         string   `json:"name"`
	URL          string   `json:"url"`
	ExpiresAt    string   `json:"expiresAt,omitempty"`
	AllowedCIDRs []string `json:"allowedCidrs"`
}

type RevokeShareRecipientRequest struct {
	ShareID     string `json:"shareId"`
	RecipientID string `json:"recipientId"`
}

type DeleteShareRequest struct {
	ShareID string `json:"shareId"`
}
