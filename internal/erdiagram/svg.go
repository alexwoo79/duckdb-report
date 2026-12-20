package erdiagram

import (
	"fmt"
	"html"
	"image/color"
	"math"
	"strings"
)

func edgeColor(theme Theme, key string) color.RGBA {
	switch key {
	case "load", "view":
		return theme.Blue
	case "map", "agg":
		return theme.Teal
	case "fill":
		return theme.Orange
	case "fk-0":
		return theme.Blue
	case "fk-1":
		return theme.Teal
	case "fk-2":
		return theme.Orange
	case "fk-3":
		return theme.Violet
	case "fk-4":
		return theme.Red
	default:
		return theme.Muted
	}
}

func columnTypeGroup(columnType string) string {
	upper := strings.ToUpper(columnType)
	switch {
	case strings.Contains(upper, "INT") ||
		strings.Contains(upper, "DECIMAL") ||
		strings.Contains(upper, "NUMERIC") ||
		strings.Contains(upper, "DOUBLE") ||
		strings.Contains(upper, "FLOAT") ||
		strings.Contains(upper, "REAL") ||
		strings.Contains(upper, "HUGEINT") ||
		strings.Contains(upper, "BIGINT") ||
		strings.Contains(upper, "SMALLINT") ||
		strings.Contains(upper, "TINYINT"):
		return "number"
	case strings.Contains(upper, "DATE"),
		strings.Contains(upper, "TIME"),
		strings.Contains(upper, "TIMESTAMP"):
		return "date"
	case strings.Contains(upper, "BOOL"):
		return "bool"
	case strings.Contains(upper, "CHAR"),
		strings.Contains(upper, "TEXT"),
		strings.Contains(upper, "STRING"),
		strings.Contains(upper, "VARCHAR"),
		strings.Contains(upper, "UUID"),
		strings.Contains(upper, "JSON"):
		return "text"
	default:
		return "other"
	}
}

func columnTypeGlyph(columnType string) string {
	switch columnTypeGroup(columnType) {
	case "number":
		return "#"
	case "date":
		return "D"
	case "bool":
		return "✓"
	case "text":
		return "T"
	default:
		return "•"
	}
}

func columnTypeColor(theme Theme, columnType string) color.RGBA {
	switch columnTypeGroup(columnType) {
	case "number":
		return theme.Blue
	case "text":
		return theme.Teal
	case "date":
		return theme.Orange
	case "bool":
		return theme.Red
	default:
		return theme.Subtle
	}
}

func cssColor(value color.RGBA) string {
	if value.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", value.R, value.G, value.B)
	}
	return fmt.Sprintf(
		"rgba(%d,%d,%d,%.4f)",
		value.R,
		value.G,
		value.B,
		float64(value.A)/255,
	)
}

func withAlpha(value color.RGBA, alpha float64) color.RGBA {
	return color.RGBA{
		R: value.R,
		G: value.G,
		B: value.B,
		A: uint8(math.Round(float64(value.A) * alpha)),
	}
}

func estimateTextWidth(text string, fontSize float64) float64 {
	width := 0.0
	for _, value := range text {
		switch {
		case value >= 0x2E80:
			width += fontSize
		case value < 128:
			width += fontSize * 0.61
		default:
			width += fontSize * 0.7
		}
	}
	return width
}

func truncateText(text string, maxWidth, fontSize float64) string {
	if text == "" || maxWidth <= 0 {
		return ""
	}
	if estimateTextWidth(text, fontSize) <= maxWidth {
		return text
	}
	runes := []rune(text)
	ellipsis := "…"
	low, high := 0, len(runes)
	for low < high {
		middle := int(math.Ceil(float64(low+high) / 2))
		candidate := string(runes[:middle]) + ellipsis
		if estimateTextWidth(candidate, fontSize) <= maxWidth {
			low = middle
		} else {
			high = middle - 1
		}
	}
	if low == 0 {
		return ellipsis
	}
	return string(runes[:low]) + ellipsis
}

// SVG renders layout as a standalone SVG document. Text and labels are
// HTML-escaped, and all positions use the bounds already computed by [Build].
func SVG(layout Layout) []byte {
	theme := layout.Theme
	width := int(math.Ceil(layout.Width))
	height := int(math.Ceil(layout.Height))
	const (
		monoFont = `"SFMono-Regular", "Cascadia Mono", Menlo, Consolas, monospace`
	)
	var builder strings.Builder
	builder.WriteString(fmt.Sprintf(
		`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="%s %s %d %d">`,
		width,
		height,
		formatFloat(layout.MinX),
		formatFloat(layout.MinY),
		width,
		height,
	))
	builder.WriteString("<title>")
	builder.WriteString(html.EscapeString(layout.Title))
	builder.WriteString("</title>")
	builder.WriteString("<defs>")
	builder.WriteString(fmt.Sprintf(
		`<pattern id="er-dots" width="22" height="22" patternUnits="userSpaceOnUse"><circle cx="1" cy="1" r="1" fill="%s"/></pattern>`,
		cssColor(theme.Grid),
	))
	for _, key := range []string{
		"load",
		"map",
		"agg",
		"fill",
		"view",
		"fk",
		"fk-0",
		"fk-1",
		"fk-2",
		"fk-3",
		"fk-4",
	} {
		colorValue := cssColor(edgeColor(theme, key))
		builder.WriteString(fmt.Sprintf(
			`<marker id="er-arrow-%s" viewBox="0 0 12 12" markerWidth="8" markerHeight="8" refX="10.5" refY="6" orient="auto" markerUnits="userSpaceOnUse"><path d="M 1 1 L 11 6 L 1 11 Z" fill="%s"/></marker>`,
			key,
			colorValue,
		))
		builder.WriteString(fmt.Sprintf(
			`<marker id="er-dot-%s" viewBox="0 0 12 12" markerWidth="8" markerHeight="8" refX="6" refY="6" orient="auto" markerUnits="userSpaceOnUse"><circle cx="6" cy="6" r="2.8" fill="%s"/></marker>`,
			key,
			colorValue,
		))
		for _, marker := range cardinalityMarkerDefinitions {
			builder.WriteString(fmt.Sprintf(
				`<marker id="er-card-%s-%s" viewBox="0 0 16 14" markerWidth="16" markerHeight="14" refX="15" refY="7" orient="auto-start-reverse" markerUnits="userSpaceOnUse"><path d="%s" fill="none" stroke="%s" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></marker>`,
				marker.Key,
				key,
				marker.Path,
				colorValue,
			))
		}
	}
	builder.WriteString("</defs>")
	builder.WriteString(fmt.Sprintf(
		`<rect x="%s" y="%s" width="%d" height="%d" fill="%s"/>`,
		formatFloat(layout.MinX),
		formatFloat(layout.MinY),
		width,
		height,
		cssColor(theme.Background),
	))
	builder.WriteString(fmt.Sprintf(
		`<rect x="%s" y="%s" width="%d" height="%d" fill="url(#er-dots)"/>`,
		formatFloat(layout.MinX),
		formatFloat(layout.MinY),
		width,
		height,
	))

	for index, group := range layout.Groups {
		builder.WriteString(fmt.Sprintf(
			`<g id="er-group-%d" data-label="%s">`,
			index,
			html.EscapeString(group.Label),
		))
		builder.WriteString(fmt.Sprintf(
			`<rect x="%s" y="%s" width="%s" height="%s" rx="16" fill="%s" fill-opacity="0.05" stroke="%s" stroke-opacity="0.52" stroke-width="1.2" stroke-dasharray="6 5"/>`,
			formatFloat(group.Left),
			formatFloat(group.Top),
			formatFloat(group.Width),
			formatFloat(group.Height),
			cssColor(group.Accent),
			cssColor(group.Accent),
		))
		label := truncateText(
			group.Label,
			math.Max(40, group.Width-54),
			10,
		)
		labelWidth := estimateTextWidth(label, 10) + 22
		labelX := group.Left + 14
		labelY := group.Top + 10
		builder.WriteString(fmt.Sprintf(
			`<rect x="%s" y="%s" width="%s" height="20" rx="10" fill="%s" stroke="%s" stroke-opacity="0.5" stroke-width="1"/>`,
			formatFloat(labelX),
			formatFloat(labelY),
			formatFloat(labelWidth),
			cssColor(theme.Panel),
			cssColor(group.Accent),
		))
		builder.WriteString(fmt.Sprintf(
			`<text x="%s" y="%s" fill="%s" font-family="%s" font-size="10" font-weight="700">%s</text>`,
			formatFloat(labelX+11),
			formatFloat(labelY+13.5),
			cssColor(group.Accent),
			html.EscapeString(monoFont),
			html.EscapeString(label),
		))
		builder.WriteString("</g>")
	}

	for index, edge := range layout.Edges {
		colorValue := cssColor(edgeColor(theme, edge.ColorKey))
		startMarker := "er-dot-" + edge.ColorKey
		endMarker := "er-arrow-" + edge.ColorKey
		if startKind, endKind, ok := edgeCardinalityMarkers(edge); ok {
			startMarker = "er-card-" + startKind + "-" + edge.ColorKey
			endMarker = "er-card-" + endKind + "-" + edge.ColorKey
		}
		label := truncateText(relationDisplayLabel(edge.Relation), 210, 10)
		labelWidth := estimateTextWidth(label, 10) + 14
		const labelHeight = 18
		builder.WriteString(fmt.Sprintf(
			`<g id="er-edge-%d" data-label="%s">`,
			index,
			html.EscapeString(edge.Relation.Name),
		))
		builder.WriteString(fmt.Sprintf(
			`<path d="%s" fill="none" stroke="%s" stroke-width="1.55" stroke-linecap="round" stroke-linejoin="round" marker-start="url(#%s)" marker-end="url(#%s)"/>`,
			edge.Path,
			colorValue,
			startMarker,
			endMarker,
		))
		builder.WriteString(fmt.Sprintf(
			`<rect x="%s" y="%s" width="%s" height="%d" rx="9" fill="%s" fill-opacity="0.96" stroke="%s" stroke-opacity="0.48"/>`,
			formatFloat(edge.LabelX-labelWidth/2),
			formatFloat(edge.LabelY-labelHeight/2),
			formatFloat(labelWidth),
			labelHeight,
			cssColor(theme.Panel),
			colorValue,
		))
		builder.WriteString(fmt.Sprintf(
			`<text x="%s" y="%s" text-anchor="middle" fill="%s" font-family="%s" font-size="10">%s</text>`,
			formatFloat(edge.LabelX),
			formatFloat(edge.LabelY+3.5),
			cssColor(theme.Text),
			html.EscapeString(monoFont),
			html.EscapeString(label),
		))
		builder.WriteString("</g>")
	}

	selectedKey := ""
	if layout.SelectedTable != nil {
		selectedKey = TableKey(normalizeRef(*layout.SelectedTable))
	}
	for index, node := range layout.Nodes {
		selected := selectedKey != "" && selectedKey == TableKey(node.Table)
		border := theme.BorderStrong
		strokeWidth := 1
		if selected {
			border = theme.Orange
			strokeWidth = 2
		}
		builder.WriteString(fmt.Sprintf(
			`<clipPath id="er-node-clip-%d"><rect x="%s" y="%s" width="%s" height="%s" rx="11"/></clipPath>`,
			index,
			formatFloat(node.X),
			formatFloat(node.Y),
			formatFloat(node.Width),
			formatFloat(node.Height),
		))
		builder.WriteString(fmt.Sprintf(
			`<g id="er-node-%d" data-label="%s">`,
			index,
			html.EscapeString(node.Table.Name),
		))
		builder.WriteString(fmt.Sprintf(
			`<rect x="%s" y="%s" width="%s" height="%s" rx="11" fill="%s" stroke="%s" stroke-width="%d"/>`,
			formatFloat(node.X),
			formatFloat(node.Y),
			formatFloat(node.Width),
			formatFloat(node.Height),
			cssColor(theme.Panel),
			cssColor(border),
			strokeWidth,
		))
		builder.WriteString(fmt.Sprintf(
			`<g clip-path="url(#er-node-clip-%d)">`,
			index,
		))
		builder.WriteString(fmt.Sprintf(
			`<rect x="%s" y="%s" width="%s" height="%d" fill="%s" fill-opacity="0.62"/>`,
			formatFloat(node.X),
			formatFloat(node.Y),
			formatFloat(node.Width),
			HeaderHeight,
			cssColor(theme.Panel3),
		))
		builder.WriteString(fmt.Sprintf(
			`<line x1="%s" y1="%s" x2="%s" y2="%s" stroke="%s" stroke-width="1"/>`,
			formatFloat(node.X),
			formatFloat(node.Y+HeaderHeight),
			formatFloat(node.X+node.Width),
			formatFloat(node.Y+HeaderHeight),
			cssColor(theme.Border),
		))
		kindLabel := nodeKindLabel(node.Table.Type, node.External)
		kindText := truncateText(kindLabel, 86, 9)
		kindWidth := estimateTextWidth(kindText, 9) + 10
		kindX := node.X + 10
		kindY := node.Y + (HeaderHeight-16)/2
		kindColor := theme.Subtle
		switch {
		case strings.Contains(strings.ToUpper(kindLabel), "VIEW"):
			kindColor = theme.Blue
		case node.External:
			kindColor = theme.Teal
		}
		builder.WriteString(fmt.Sprintf(
			`<rect x="%s" y="%s" width="%s" height="16" rx="4" fill="%s" stroke="%s" stroke-opacity="0.45" stroke-width="1"/>`,
			formatFloat(kindX),
			formatFloat(kindY),
			formatFloat(kindWidth),
			cssColor(theme.Panel),
			cssColor(kindColor),
		))
		builder.WriteString(fmt.Sprintf(
			`<text x="%s" y="%s" fill="%s" font-family="%s" font-size="9" font-weight="700">%s</text>`,
			formatFloat(kindX+5),
			formatFloat(kindY+10.15),
			cssColor(kindColor),
			html.EscapeString(monoFont),
			html.EscapeString(kindText),
		))
		nameX := kindX + kindWidth + 8
		name := truncateText(
			node.Table.Name,
			math.Max(30, node.Width-(nameX-node.X)-10),
			12.5,
		)
		builder.WriteString(fmt.Sprintf(
			`<text x="%s" y="%s" fill="%s" font-family="%s" font-size="12.5" font-weight="600">%s</text>`,
			formatFloat(nameX),
			formatFloat(node.Y+HeaderHeight/2+4.4),
			cssColor(theme.Text),
			html.EscapeString(monoFont),
			html.EscapeString(name),
		))

		for columnIndex, column := range node.Visible {
			rowY := node.Y + HeaderHeight + ColumnsPadding +
				float64(columnIndex)*ColumnHeight
			rowCenter := rowY + ColumnHeight/2
			if column.IsKey {
				builder.WriteString(fmt.Sprintf(
					`<rect x="%s" y="%s" width="%s" height="%d" fill="%s" fill-opacity="0.08"/>`,
					formatFloat(node.X),
					formatFloat(rowY),
					formatFloat(node.Width),
					ColumnHeight,
					cssColor(theme.Orange),
				))
			} else if column.IsRelevant {
				builder.WriteString(fmt.Sprintf(
					`<rect x="%s" y="%s" width="%s" height="%d" fill="%s" fill-opacity="0.09"/>`,
					formatFloat(node.X),
					formatFloat(rowY),
					formatFloat(node.Width),
					ColumnHeight,
					cssColor(theme.Blue),
				))
			}
			if column.IsKey {
				builder.WriteString(fmt.Sprintf(
					`<circle cx="%s" cy="%s" r="2.6" fill="none" stroke="%s" stroke-width="1.4"/>`,
					formatFloat(node.X+10),
					formatFloat(rowCenter),
					cssColor(theme.Orange),
				))
				builder.WriteString(fmt.Sprintf(
					`<path d="M %s %s H %s M %s %s v 2" fill="none" stroke="%s" stroke-width="1.4" stroke-linecap="round"/>`,
					formatFloat(node.X+13),
					formatFloat(rowCenter),
					formatFloat(node.X+19),
					formatFloat(node.X+17),
					formatFloat(rowCenter),
					cssColor(theme.Orange),
				))
			} else {
				glyph := "•"
				glyphColor := theme.Subtle
				if column.Type != "" {
					glyph = columnTypeGlyph(column.Type)
					glyphColor = columnTypeColor(theme, column.Type)
				}
				builder.WriteString(fmt.Sprintf(
					`<text x="%s" y="%s" fill="%s" font-family="%s" font-size="10" font-weight="700">%s</text>`,
					formatFloat(node.X+10),
					formatFloat(rowCenter+3.5),
					cssColor(glyphColor),
					html.EscapeString(monoFont),
					html.EscapeString(glyph),
				))
			}
			typeText := ""
			typeWidth := 0.0
			if column.Type != "" {
				typeText = truncateText(
					column.Type,
					math.Max(30, node.Width*0.38),
					10.5,
				)
				typeWidth = estimateTextWidth(typeText, 10.5)
			}
			columnName := truncateText(
				column.Name,
				math.Max(30, node.Width-44-boolWidth(typeWidth > 0, typeWidth+8)),
				12,
			)
			builder.WriteString(fmt.Sprintf(
				`<text x="%s" y="%s" fill="%s" font-family="%s" font-size="12" font-weight="500">%s</text>`,
				formatFloat(node.X+26),
				formatFloat(rowCenter+4.2),
				cssColor(theme.Text),
				html.EscapeString(monoFont),
				html.EscapeString(columnName),
			))
			if typeText != "" {
				builder.WriteString(fmt.Sprintf(
					`<text x="%s" y="%s" text-anchor="end" fill="%s" font-family="%s" font-size="10.5">%s</text>`,
					formatFloat(node.X+node.Width-10),
					formatFloat(rowCenter+3.7),
					cssColor(theme.Subtle),
					html.EscapeString(monoFont),
					html.EscapeString(typeText),
				))
			}
		}

		if node.HasFooter {
			footerY := node.Y + node.Height - FooterHeight
			footerText := fmt.Sprintf("共 %d 个字段", len(node.Columns))
			if node.Hidden > 0 {
				footerText = fmt.Sprintf("+%d 个字段", node.Hidden)
			}
			builder.WriteString(fmt.Sprintf(
				`<line x1="%s" y1="%s" x2="%s" y2="%s" stroke="%s" stroke-width="1"/>`,
				formatFloat(node.X),
				formatFloat(footerY),
				formatFloat(node.X+node.Width),
				formatFloat(footerY),
				cssColor(theme.Border),
			))
			builder.WriteString(fmt.Sprintf(
				`<text x="%s" y="%s" fill="%s" font-family="%s" font-size="10">%s</text>`,
				formatFloat(node.X+10),
				formatFloat(footerY+FooterHeight/2+3.5),
				cssColor(theme.Blue),
				html.EscapeString(monoFont),
				html.EscapeString(footerText),
			))
		}
		builder.WriteString("</g></g>")
	}
	builder.WriteString("</svg>")
	return []byte(builder.String())
}

func boolWidth(condition bool, value float64) float64 {
	if condition {
		return value
	}
	return 0
}
