package ui

import (
	"errors"
	"strings"
)

type ElementMatches struct {
	Status     string `json:"status"`
	SnapshotID string `json:"snapshot_id,omitempty"`
	Candidates []Node `json:"candidates"`
}

type ElementSelectionError struct {
	Matches ElementMatches
}

func (e *ElementSelectionError) Error() string {
	switch e.Matches.Status {
	case "ambiguous":
		return "ambiguous_element: multiple controls have that exact label and role; no action was taken"
	case "unavailable":
		return "element_unavailable: the matched control does not support this action"
	default:
		return "element_not_found: no control has that exact label and role"
	}
}

func validateSelector(a Args) error {
	if strings.TrimSpace(a.Label) == "" || len(a.Label) > 512 || strings.IndexByte(a.Label, 0) >= 0 ||
		strings.TrimSpace(a.Role) == "" || len(a.Role) > 64 || strings.IndexByte(a.Role, 0) >= 0 {
		return errors.New("invalid_input: specify an exact label and role (up to 512 and 64 bytes)")
	}
	return nil
}

func findElements(view View, a Args) (ElementMatches, Node) {
	matches := ElementMatches{Status: "not_found", Candidates: []Node{}}
	var selected Node
	for _, n := range view.Nodes {
		if n.Role == "protected" || n.Role != a.Role || n.Label != a.Label || n.labelTruncated {
			continue
		}
		matches.Candidates = append(matches.Candidates, n)
		selected = n
	}
	switch len(matches.Candidates) {
	case 0:
	case 1:
		matches.Status = "unique"
	default:
		matches.Status = "ambiguous"
	}
	return matches, selected
}
