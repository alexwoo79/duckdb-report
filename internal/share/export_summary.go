package share

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/alexwoo79/duckdb-report/internal/model"
)

var summaryIdentifierColumnPattern = regexp.MustCompile(
	`(?i)(?:^id$|编号|序号|代码|行号|标识)`,
)

type exportSummary struct {
	total        int64
	unit         exportSummaryUnit
	cells        []exportSummaryCell
	hasAggregate bool
}

type exportSummaryCell struct {
	kind  string
	value any
}

type exportSummaryUnit uint8

const (
	exportSummaryUnitRaw exportSummaryUnit = iota
	exportSummaryUnitWan
	exportSummaryUnitYi
)

func normalizeExportSummaryUnit(value string) (exportSummaryUnit, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "raw", "原值":
		return exportSummaryUnitRaw, nil
	case "wan", "万":
		return exportSummaryUnitWan, nil
	case "yi", "亿":
		return exportSummaryUnitYi, nil
	default:
		return exportSummaryUnitRaw, fmt.Errorf("不支持的汇总单位 %q", value)
	}
}

func (unit exportSummaryUnit) divisor() float64 {
	switch unit {
	case exportSummaryUnitWan:
		return 10_000
	case exportSummaryUnitYi:
		return 100_000_000
	default:
		return 1
	}
}

func (unit exportSummaryUnit) totalLabel() string {
	switch unit {
	case exportSummaryUnitWan:
		return "合计（万）"
	case exportSummaryUnitYi:
		return "合计（亿）"
	default:
		return "合计"
	}
}

func buildExportSummary(
	total int64,
	columns []model.ShareColumn,
	summaries []columnSummary,
	unit exportSummaryUnit,
) *exportSummary {
	if len(columns) == 0 || len(summaries) != len(columns) {
		return nil
	}
	result := &exportSummary{
		total: total,
		unit:  unit,
		cells: make([]exportSummaryCell, len(columns)),
	}
	for index, column := range columns {
		summary := summaries[index]
		identifier := summaryIdentifierColumnPattern.MatchString(column.Name)
		average := rateLikeColumn(column.Name)
		canSummarize := !identifier && (summary.NumericCount > 0 || average)
		cell := exportSummaryCell{}
		switch {
		case !canSummarize:
			cell.kind = "非空"
			cell.value = summary.Count
		case average:
			cell.kind = "均值"
			cell.value = summary.Avg
		default:
			cell.kind = "合计"
			cell.value = summary.Sum
		}
		result.cells[index] = cell
		if cell.kind != "非空" && cell.value != nil {
			result.hasAggregate = true
		}
	}
	return result
}

func (summary *exportSummary) formattedRow() []string {
	if summary == nil {
		return nil
	}
	row := make([]string, len(summary.cells))
	for index, cell := range summary.cells {
		parts := make([]string, 0, 2)
		if index == 0 {
			label := "汇总"
			if !summary.hasAggregate {
				label += " · " + formatExportSummaryInteger(summary.total) + " 条"
			}
			parts = append(parts, label)
		}
		if cell.kind != "" {
			kind := cell.kind
			value := ""
			if cell.kind == "合计" {
				kind = summary.unit.totalLabel()
				value = formatExportSummaryTotal(cell.value, summary.unit)
			} else {
				value = formatExportSummaryValue(cell.value)
			}
			if value != "" {
				kind += " " + value
			}
			parts = append(parts, kind)
		}
		row[index] = strings.Join(parts, " · ")
	}
	return row
}

func formatExportSummaryTotal(value any, unit exportSummaryUnit) string {
	if unit == exportSummaryUnitRaw {
		return formatExportSummaryValue(value)
	}
	number, ok := exportSummaryNumber(value)
	if !ok {
		return formatExportSummaryValue(value)
	}
	if math.IsNaN(number) || math.IsInf(number, 0) {
		return fmt.Sprint(number)
	}
	text := strconv.FormatFloat(number/unit.divisor(), 'f', 2, 64)
	if text == "-0.00" {
		text = "0.00"
	}
	integer, fraction, _ := strings.Cut(text, ".")
	return groupExportSummaryInteger(integer) + "." + fraction
}

func formatExportSummaryValue(value any) string {
	switch typed := value.(type) {
	case nil:
		return "—"
	case int:
		return formatExportSummaryInteger(int64(typed))
	case int8:
		return formatExportSummaryInteger(int64(typed))
	case int16:
		return formatExportSummaryInteger(int64(typed))
	case int32:
		return formatExportSummaryInteger(int64(typed))
	case int64:
		return formatExportSummaryInteger(typed)
	case uint:
		return formatExportSummaryUnsigned(uint64(typed))
	case uint8:
		return formatExportSummaryUnsigned(uint64(typed))
	case uint16:
		return formatExportSummaryUnsigned(uint64(typed))
	case uint32:
		return formatExportSummaryUnsigned(uint64(typed))
	case uint64:
		return formatExportSummaryUnsigned(typed)
	case float32:
		return formatExportSummaryFloat(float64(typed))
	case float64:
		return formatExportSummaryFloat(typed)
	default:
		text := strings.TrimSpace(fmt.Sprint(value))
		if text == "" {
			return "—"
		}
		return text
	}
}

func exportSummaryNumber(value any) (float64, bool) {
	switch typed := value.(type) {
	case int:
		return float64(typed), true
	case int8:
		return float64(typed), true
	case int16:
		return float64(typed), true
	case int32:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case uint:
		return float64(typed), true
	case uint8:
		return float64(typed), true
	case uint16:
		return float64(typed), true
	case uint32:
		return float64(typed), true
	case uint64:
		return float64(typed), true
	case float32:
		return float64(typed), true
	case float64:
		return typed, true
	default:
		return 0, false
	}
}

func formatExportSummaryInteger(value int64) string {
	return groupExportSummaryInteger(strconv.FormatInt(value, 10))
}

func formatExportSummaryUnsigned(value uint64) string {
	return groupExportSummaryInteger(strconv.FormatUint(value, 10))
}

func formatExportSummaryFloat(value float64) string {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return fmt.Sprint(value)
	}
	text := strconv.FormatFloat(value, 'f', 2, 64)
	text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	if text == "-0" {
		text = "0"
	}
	integer, fraction, hasFraction := strings.Cut(text, ".")
	integer = groupExportSummaryInteger(integer)
	if hasFraction {
		return integer + "." + fraction
	}
	return integer
}

func groupExportSummaryInteger(value string) string {
	sign := ""
	if strings.HasPrefix(value, "-") {
		sign = "-"
		value = strings.TrimPrefix(value, "-")
	}
	if len(value) <= 3 {
		return sign + value
	}
	firstGroup := len(value) % 3
	if firstGroup == 0 {
		firstGroup = 3
	}
	var builder strings.Builder
	builder.Grow(len(sign) + len(value) + (len(value)-1)/3)
	builder.WriteString(sign)
	builder.WriteString(value[:firstGroup])
	for index := firstGroup; index < len(value); index += 3 {
		builder.WriteByte(',')
		builder.WriteString(value[index : index+3])
	}
	return builder.String()
}
