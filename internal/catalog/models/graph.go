package models

import (
	"fmt"
	"time"
)

type EdgeKind string

const (
	EdgeKindMandatoryInvoke   EdgeKind = "mandatory_invoke"
	EdgeKindConditionalInvoke EdgeKind = "conditional_invoke"
	EdgeKindSpawnsAgent       EdgeKind = "spawns_agent"
	EdgeKindHandoffPartner    EdgeKind = "handoff_partner"
	EdgeKindReferencesFile    EdgeKind = "references_file"
	EdgeKindConflictsWith     EdgeKind = "conflicts_with"
)

func ParseEdgeKind(raw string) (EdgeKind, error) {
	switch EdgeKind(raw) {
	case EdgeKindMandatoryInvoke,
		EdgeKindConditionalInvoke,
		EdgeKindSpawnsAgent,
		EdgeKindHandoffPartner,
		EdgeKindReferencesFile,
		EdgeKindConflictsWith:
		return EdgeKind(raw), nil
	default:
		return "", fmt.Errorf("ParseEdgeKind: %w: %q", ErrInvalidInput, raw)
	}
}

type EdgeOrigin string

const (
	EdgeOriginAST EdgeOrigin = "ast"
	EdgeOriginJev EdgeOrigin = "jev"
)

type EdgeVerdict string

const (
	EdgeVerdictConfirmed EdgeVerdict = "confirmed"
	EdgeVerdictDismissed EdgeVerdict = "dismissed"
	EdgeVerdictReset     EdgeVerdict = "reset"
)

func ParseEdgeVerdict(raw string) (EdgeVerdict, error) {
	switch EdgeVerdict(raw) {
	case EdgeVerdictConfirmed, EdgeVerdictDismissed, EdgeVerdictReset:
		return EdgeVerdict(raw), nil
	default:
		return "", fmt.Errorf("ParseEdgeVerdict: %w: %q", ErrInvalidInput, raw)
	}
}

type MarkdownBlock struct {
	ID        string `json:"id"`
	LineStart int    `json:"lineStart"`
	LineEnd   int    `json:"lineEnd"`
	Heading   string `json:"heading"`
	Text      string `json:"text"`
}

type GraphEdge struct {
	ID                string      `json:"id"`
	FromEntityID      string      `json:"fromEntityId"`
	ToEntityID        string      `json:"toEntityId"`
	TargetSlug        string      `json:"targetSlug"`
	EdgeKind          EdgeKind    `json:"edgeKind"`
	Origin            EdgeOrigin  `json:"origin"`
	Probability       float64     `json:"probability"`
	BlockID           string      `json:"blockId"`
	LineStart         int         `json:"lineStart"`
	LineEnd           int         `json:"lineEnd"`
	QuoteText         string      `json:"quoteText"`
	SourceSHA256      string      `json:"sourceSha256"`
	Verdict           EdgeVerdict `json:"verdict"`
	BrokenInHarnesses []HarnessID `json:"brokenInHarnesses"`
}

type EdgeOverride struct {
	FromEntityID string      `json:"fromEntityId"`
	TargetSlug   string      `json:"targetSlug"`
	EdgeKind     EdgeKind    `json:"edgeKind"`
	Verdict      EdgeVerdict `json:"verdict"`
	UpdatedAt    time.Time   `json:"updatedAt"`
}
