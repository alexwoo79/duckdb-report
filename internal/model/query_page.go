package model

const (
	// QueryParamText renders a single-line text input.
	QueryParamText = "text"
	// QueryParamTextarea renders a multiline text input.
	QueryParamTextarea = "textarea"
	// QueryParamNumber renders a numeric input.
	QueryParamNumber = "number"
	// QueryParamDate renders a date input.
	QueryParamDate = "date"
	// QueryParamSelect renders a single-choice select input.
	QueryParamSelect = "select"

	// QueryParamOptionManual uses the saved list of literal options.
	QueryParamOptionManual = "manual"
	// QueryParamOptionDistinct loads sorted DISTINCT values from a column.
	QueryParamOptionDistinct = "distinct"
)

// QueryPageParameter defines one named input expected by a saved query page.
type QueryPageParameter struct {
	Key          string   `json:"key"`
	Label        string   `json:"label"`
	Type         string   `json:"type"`
	Required     bool     `json:"required"`
	DefaultValue string   `json:"defaultValue"`
	Placeholder  string   `json:"placeholder"`
	Options      []string `json:"options,omitempty"`
	OptionSource string   `json:"optionSource,omitempty"`
	OptionColumn string   `json:"optionColumn,omitempty"`
}

// QueryPage is a saved read-only SQL query with optional parameters, either
// stored inline or loaded from a workspace SQL file.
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

// QueryPageRunRequest identifies a saved query page and supplies values for its
// declared parameters.
type QueryPageRunRequest struct {
	ID     string            `json:"id"`
	Params map[string]string `json:"params"`
}

// QueryPageRunResult wraps the executed query result with the query page ID
// and the resolved SQL file path, when the page uses a file.
type QueryPageRunResult struct {
	QueryPageID     string `json:"queryPageId"`
	ResolvedSQLFile string `json:"resolvedSqlFile"`
	QueryResult
}
