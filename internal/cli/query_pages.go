package cli

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/model"
	"github.com/alexwoo79/duckdb-report/internal/querypage"
	"github.com/alexwoo79/duckdb-report/internal/workspace"
	"github.com/spf13/cobra"
)

type queryPageSummary struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	SQLFile        string `json:"sqlFile"`
	InlineSQL      bool   `json:"inlineSql"`
	ParameterCount int    `json:"parameterCount"`
	MaxRows        int    `json:"maxRows"`
	UpdatedAt      string `json:"updatedAt"`
}

func newQueryPageCommand(exampleFS fs.FS, options *rootOptions) *cobra.Command {
	command := &cobra.Command{
		Use:   "query-page",
		Short: "Inspect and run saved parameterized query pages",
		Args:  cobra.NoArgs,
	}
	command.AddCommand(
		newQueryPageListCommand(options),
		newQueryPageShowCommand(options),
		newQueryPageRunCommand(exampleFS, options),
	)
	return command
}

func newQueryPageListCommand(options *rootOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List saved query pages",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			store, err := openCommandStore(options)
			if err != nil {
				return err
			}
			pages, err := store.LoadQueryPages()
			if err != nil {
				return fmt.Errorf("load query pages: %w", err)
			}
			summaries := make([]queryPageSummary, 0, len(pages))
			for _, page := range pages {
				summaries = append(summaries, queryPageSummary{
					ID:             page.ID,
					Name:           page.Name,
					Description:    page.Description,
					SQLFile:        page.SQLFile,
					InlineSQL:      page.SQLFile == "",
					ParameterCount: len(page.Parameters),
					MaxRows:        page.MaxRows,
					UpdatedAt:      page.UpdatedAt,
				})
			}
			return writeResult(
				command.OutOrStdout(),
				options.json,
				summaries,
				func() error {
					return writeQueryPageList(command.OutOrStdout(), summaries)
				},
			)
		},
	}
}

func newQueryPageShowCommand(options *rootOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "show <id>",
		Short: "Show a saved query page",
		Args:  cobra.ExactArgs(1),
		RunE: func(command *cobra.Command, args []string) error {
			store, err := openCommandStore(options)
			if err != nil {
				return err
			}
			pages, err := store.LoadQueryPages()
			if err != nil {
				return fmt.Errorf("load query pages: %w", err)
			}
			page, err := findQueryPage(pages, args[0])
			if err != nil {
				return err
			}
			return writeResult(
				command.OutOrStdout(),
				options.json,
				page,
				func() error {
					return writeQueryPageDetail(command.OutOrStdout(), page)
				},
			)
		},
	}
}

func newQueryPageRunCommand(
	exampleFS fs.FS,
	options *rootOptions,
) *cobra.Command {
	var parameterValues []string
	command := &cobra.Command{
		Use:   "run <id>",
		Short: "Run a saved read-only query page",
		Args:  cobra.ExactArgs(1),
		RunE: func(command *cobra.Command, args []string) error {
			parameters, err := parseKeyValues(parameterValues)
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(command.Context(), 60*time.Second)
			defer cancel()
			return useRuntime(
				ctx,
				exampleFS,
				options,
				func(runtime *cliRuntime) error {
					result, err := querypage.Run(
						ctx,
						runtime.store,
						runtime.database,
						model.QueryPageRunRequest{
							ID:     args[0],
							Params: parameters,
						},
					)
					if err != nil {
						return err
					}
					return writeResult(
						command.OutOrStdout(),
						options.json,
						result,
						func() error {
							return writeQueryText(
								command.OutOrStdout(),
								queryResultView{
									Columns:   result.Columns,
									Rows:      result.Rows,
									RowCount:  result.RowCount,
									Truncated: result.Truncated,
								},
							)
						},
					)
				},
			)
		},
	}
	command.Flags().StringArrayVar(
		&parameterValues,
		"param",
		nil,
		"query parameter in key=value form (repeatable)",
	)
	return command
}

func openCommandStore(options *rootOptions) (*workspace.Store, error) {
	root, err := workspaceFor(options)
	if err != nil {
		return nil, err
	}
	store, err := workspace.Open(root, nil)
	if err != nil {
		return nil, fmt.Errorf("open workspace: %w", err)
	}
	return store, nil
}

func findQueryPage(
	pages []model.QueryPage,
	id string,
) (model.QueryPage, error) {
	id = strings.TrimSpace(id)
	for _, page := range pages {
		if page.ID == id {
			return page, nil
		}
	}
	return model.QueryPage{}, fmt.Errorf("query page %q does not exist", id)
}

func writeQueryPageList(writer io.Writer, pages []queryPageSummary) error {
	table := tabwriter.NewWriter(writer, 0, 4, 2, ' ', 0)
	if _, err := fmt.Fprintln(table, "ID\tNAME\tSOURCE\tPARAMETERS\tMAX ROWS"); err != nil {
		return err
	}
	for _, page := range pages {
		source := page.SQLFile
		if page.InlineSQL {
			source = "inline"
		}
		if _, err := fmt.Fprintf(
			table,
			"%s\t%s\t%s\t%d\t%d\n",
			page.ID,
			page.Name,
			source,
			page.ParameterCount,
			page.MaxRows,
		); err != nil {
			return err
		}
	}
	return table.Flush()
}

func writeQueryPageDetail(writer io.Writer, page model.QueryPage) error {
	if _, err := fmt.Fprintf(
		writer,
		"id:          %s\nname:        %s\n",
		page.ID,
		page.Name,
	); err != nil {
		return err
	}
	if page.Description != "" {
		if _, err := fmt.Fprintf(writer, "description: %s\n", page.Description); err != nil {
			return err
		}
	}
	if page.SQLFile != "" {
		if _, err := fmt.Fprintf(writer, "sql file:    %s\n", page.SQLFile); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(writer, "max rows:    %d\n", page.MaxRows); err != nil {
		return err
	}
	if len(page.Parameters) > 0 {
		if _, err := fmt.Fprintln(writer, "parameters:"); err != nil {
			return err
		}
		for _, parameter := range page.Parameters {
			required := ""
			if parameter.Required {
				required = ", required"
			}
			optionSource := ""
			if parameter.Type == model.QueryParamSelect &&
				parameter.OptionSource == model.QueryParamOptionDistinct {
				optionSource = ", distinct: " + parameter.OptionColumn
			}
			if _, err := fmt.Fprintf(
				writer,
				"  %s (%s%s%s)\n",
				parameter.Key,
				parameter.Type,
				required,
				optionSource,
			); err != nil {
				return err
			}
		}
	}
	if page.SQLFile == "" {
		if _, err := fmt.Fprintf(writer, "sql:\n%s\n", strings.TrimSpace(page.SQL)); err != nil {
			return err
		}
	}
	return nil
}
