package model

const (
	QueryParamText     = "text"
	QueryParamTextarea = "textarea"
	QueryParamNumber   = "number"
	QueryParamDate     = "date"
	QueryParamSelect   = "select"
)

type QueryPageParameter struct {
	Key          string   `json:"key"`
	Label        string   `json:"label"`
	Type         string   `json:"type"`
	Required     bool     `json:"required"`
	DefaultValue string   `json:"defaultValue"`
	Placeholder  string   `json:"placeholder"`
	Options      []string `json:"options,omitempty"`
}

type QueryPage struct {
	ID          string               `json:"id"`
	Name        string               `json:"name"`
	Description string               `json:"description"`
	SQLFile     string               `json:"sqlFile"`
	SQL         string               `json:"sql"`
	Parameters  []QueryPageParameter `json:"parameters"`
	MaxRows     int                  `json:"maxRows"`
	CreatedAt   string               `json:"createdAt"`
	UpdatedAt   string               `json:"updatedAt"`
}

type QueryPageRunRequest struct {
	ID     string            `json:"id"`
	Params map[string]string `json:"params"`
}

type QueryPageRunResult struct {
	QueryPageID     string `json:"queryPageId"`
	ResolvedSQLFile string `json:"resolvedSqlFile"`
	QueryResult
}
