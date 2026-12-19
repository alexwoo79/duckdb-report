package erdiagram

import "strings"

type cardinalityMarkerDefinition struct {
	Key  string
	Path string
}

var cardinalityMarkerDefinitions = []cardinalityMarkerDefinition{
	{
		Key:  "many",
		Path: "M 4 7 L 15 2 M 4 7 L 15 7 M 4 7 L 15 12",
	},
	{
		Key:  "one",
		Path: "M 12 2 V 12",
	},
	{
		Key:  "zero-one",
		Path: "M 4.1 7 A 2.4 2.4 0 1 1 8.9 7 A 2.4 2.4 0 1 1 4.1 7 M 12 2 V 12",
	},
	{
		Key:  "zero-many",
		Path: "M 1.8 7 A 2.2 2.2 0 1 1 6.2 7 A 2.2 2.2 0 1 1 1.8 7 M 8.5 7 L 15 2 M 8.5 7 L 15 7 M 8.5 7 L 15 12",
	},
	{
		Key:  "one-many",
		Path: "M 5 2 V 12 M 9 7 L 15 2 M 9 7 L 15 7 M 9 7 L 15 12",
	},
}

func cardinalityMarkerKind(token string) string {
	normalized := strings.ToUpper(
		strings.ReplaceAll(strings.TrimSpace(token), " ", ""),
	)
	switch normalized {
	case "N":
		return "many"
	case "1":
		return "one"
	case "0..1":
		return "zero-one"
	case "0..N":
		return "zero-many"
	case "1..N":
		return "one-many"
	default:
		return ""
	}
}

func cardinalityMarkerPair(
	value string,
) (string, string, bool) {
	parts := strings.Split(value, ":")
	if len(parts) != 2 {
		return "", "", false
	}
	start := cardinalityMarkerKind(parts[0])
	end := cardinalityMarkerKind(parts[1])
	if start == "" || end == "" {
		return "", "", false
	}
	return start, end, true
}

func edgeCardinalityMarkers(
	edge Edge,
) (string, string, bool) {
	return cardinalityMarkerPair(edge.Relation.Cardinality)
}
