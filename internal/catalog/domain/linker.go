package domain

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

var (
	markdownLinkPattern = regexp.MustCompile(`\[[^\]]+\]\(([^)\s]+)\)`)
	backtickPattern     = regexp.MustCompile("`([a-zA-Z0-9][a-zA-Z0-9_.:/-]*)`")
	slashSkillPattern   = regexp.MustCompile(`/skill:([a-zA-Z0-9][a-zA-Z0-9_-]*)`)
	dollarSlugPattern   = regexp.MustCompile(`\$([a-zA-Z0-9][a-zA-Z0-9_-]*)`)
)

type DetectBrokenEdgesParams struct {
	Entities    []models.Entity
	Edges       []models.GraphEdge
	Policies    []models.PolicyRule
	Harnesses   []models.HarnessDescriptor
	ProjectRoot string
}

type BrokenEdgesResult struct {
	Edges  []models.GraphEdge
	Issues []models.DoctorIssue
}

type edgeDedupKey struct {
	fromEntityID string
	targetSlug   string
	edgeKind     models.EdgeKind
}

type slugScopeKey struct {
	projectRoot   string
	canonicalName string
}

type resolvedEntityResult struct {
	entity models.Entity
	found  bool
}

type entitySlugIndex struct {
	byScoped map[slugScopeKey]models.Entity
}

func buildEntitySlugIndex(entities []models.Entity) entitySlugIndex {
	byScoped := make(map[slugScopeKey]models.Entity, len(entities))
	for _, entity := range entities {
		if entity.CanonicalName == "" {
			continue
		}
		key := slugScopeKey{
			projectRoot:   entity.ProjectRoot,
			canonicalName: entity.CanonicalName,
		}
		byScoped[key] = entity
	}
	return entitySlugIndex{byScoped: byScoped}
}

func (index entitySlugIndex) resolve(projectRoot, slug string) resolvedEntityResult {
	if slug == "" {
		return resolvedEntityResult{}
	}
	if projectRoot != "" {
		projectKey := slugScopeKey{projectRoot: projectRoot, canonicalName: slug}
		if entity, ok := index.byScoped[projectKey]; ok {
			return resolvedEntityResult{entity: entity, found: true}
		}
	}
	globalKey := slugScopeKey{projectRoot: "", canonicalName: slug}
	if entity, ok := index.byScoped[globalKey]; ok {
		return resolvedEntityResult{entity: entity, found: true}
	}
	return resolvedEntityResult{}
}

type matchSpan struct {
	lineStart int
	lineEnd   int
	quoteText string
}

func computeMatchSpan(block models.MarkdownBlock, matchStart, matchEnd int) matchSpan {
	baseLine := block.LineStart
	if baseLine <= 0 {
		baseLine = 1
	}
	lineStart := baseLine + strings.Count(block.Text[:matchStart], "\n")
	lineEnd := lineStart + strings.Count(block.Text[matchStart:matchEnd], "\n")

	quoteStart := strings.LastIndex(block.Text[:matchStart], "\n")
	if quoteStart < 0 {
		quoteStart = 0
	} else {
		quoteStart++
	}

	quoteEndOffset := strings.Index(block.Text[matchEnd:], "\n")
	quoteEnd := len(block.Text)
	if quoteEndOffset >= 0 {
		quoteEnd = matchEnd + quoteEndOffset
	}

	return matchSpan{
		lineStart: lineStart,
		lineEnd:   lineEnd,
		quoteText: strings.TrimSpace(block.Text[quoteStart:quoteEnd]),
	}
}

func BuildASTEdges(entities []models.Entity, overrides []models.EdgeOverride) []models.GraphEdge {
	slugIndex := buildEntitySlugIndex(entities)
	byPath := make(map[string]models.Entity, len(entities))
	for _, entity := range entities {
		if entity.CanonicalPath != "" {
			byPath[filepath.Clean(entity.CanonicalPath)] = entity
		}
	}

	overrideMap := make(map[edgeDedupKey]models.EdgeVerdict, len(overrides))
	for _, override := range overrides {
		key := edgeDedupKey{
			fromEntityID: override.FromEntityID,
			targetSlug:   override.TargetSlug,
			edgeKind:     override.EdgeKind,
		}
		overrideMap[key] = override.Verdict
	}

	seen := make(map[edgeDedupKey]bool)
	var edges []models.GraphEdge

	addEdge := func(edge models.GraphEdge) {
		key := edgeDedupKey{
			fromEntityID: edge.FromEntityID,
			targetSlug:   edge.TargetSlug,
			edgeKind:     edge.EdgeKind,
		}
		if seen[key] {
			return
		}
		seen[key] = true
		if verdict, ok := overrideMap[key]; ok {
			edge.Verdict = verdict
		}
		edge.ID = fmt.Sprintf("ast:%s:%s:%s", edge.FromEntityID, edge.EdgeKind, edge.TargetSlug)
		edges = append(edges, edge)
	}

	for _, entity := range entities {
		for _, skillSlug := range entity.Frontmatter.Skills {
			trimmed := strings.TrimSpace(skillSlug)
			if trimmed == "" || trimmed == entity.CanonicalName {
				continue
			}
			toID := ""
			resolved := slugIndex.resolve(entity.ProjectRoot, trimmed)
			if resolved.found {
				toID = resolved.entity.ID
			}
			addEdge(models.GraphEdge{
				FromEntityID: entity.ID,
				ToEntityID:   toID,
				TargetSlug:   trimmed,
				EdgeKind:     models.EdgeKindMandatoryInvoke,
				Origin:       models.EdgeOriginAST,
				Probability:  1.0,
				QuoteText:    fmt.Sprintf("skills: %s", trimmed),
				SourceSHA256: entity.ContentSHA256,
			})
		}

		for _, block := range entity.Blocks {
			extractLinkEdges(entity, block, byPath, addEdge)
			extractMentionEdges(entity, block, slugIndex, addEdge)
		}
	}

	return edges
}

func extractLinkEdges(
	entity models.Entity,
	block models.MarkdownBlock,
	byPath map[string]models.Entity,
	addEdge func(models.GraphEdge),
) {
	matchIndices := markdownLinkPattern.FindAllStringSubmatchIndex(block.Text, -1)
	baseDir := filepath.Dir(entity.CanonicalPath)

	for _, indices := range matchIndices {
		if len(indices) < 4 {
			continue
		}
		rawTarget := strings.TrimSpace(block.Text[indices[2]:indices[3]])
		if rawTarget == "" || strings.HasPrefix(rawTarget, "http://") || strings.HasPrefix(rawTarget, "https://") || strings.HasPrefix(rawTarget, "#") {
			continue
		}

		cleanTarget := strings.Split(rawTarget, "#")[0]
		if cleanTarget == "" {
			continue
		}

		span := computeMatchSpan(block, indices[0], indices[1])

		if entity.CanonicalPath != "" {
			resolved := filepath.Clean(filepath.Join(baseDir, cleanTarget))
			if targetEntity, ok := byPath[resolved]; ok && targetEntity.ID != entity.ID {
				addEdge(models.GraphEdge{
					FromEntityID: entity.ID,
					ToEntityID:   targetEntity.ID,
					TargetSlug:   targetEntity.CanonicalName,
					EdgeKind:     models.EdgeKindMandatoryInvoke,
					Origin:       models.EdgeOriginAST,
					Probability:  1.0,
					BlockID:      block.ID,
					LineStart:    span.lineStart,
					LineEnd:      span.lineEnd,
					QuoteText:    span.quoteText,
					SourceSHA256: entity.ContentSHA256,
				})
				continue
			}
		}

		if strings.HasPrefix(cleanTarget, "references/") || strings.HasPrefix(cleanTarget, "scripts/") {
			addEdge(models.GraphEdge{
				FromEntityID: entity.ID,
				TargetSlug:   cleanTarget,
				EdgeKind:     models.EdgeKindReferencesFile,
				Origin:       models.EdgeOriginAST,
				Probability:  1.0,
				BlockID:      block.ID,
				LineStart:    span.lineStart,
				LineEnd:      span.lineEnd,
				QuoteText:    span.quoteText,
				SourceSHA256: entity.ContentSHA256,
			})
		}
	}
}

func extractMentionEdges(
	entity models.Entity,
	block models.MarkdownBlock,
	slugIndex entitySlugIndex,
	addEdge func(models.GraphEdge),
) {
	patterns := []*regexp.Regexp{backtickPattern, slashSkillPattern, dollarSlugPattern}
	for _, pattern := range patterns {
		matchIndices := pattern.FindAllStringSubmatchIndex(block.Text, -1)
		for _, indices := range matchIndices {
			if len(indices) < 4 {
				continue
			}
			slug := strings.TrimSpace(block.Text[indices[2]:indices[3]])
			if slug == "" || slug == entity.CanonicalName {
				continue
			}
			resolved := slugIndex.resolve(entity.ProjectRoot, slug)
			if !resolved.found || resolved.entity.ID == entity.ID {
				continue
			}

			edgeKind := models.EdgeKindConditionalInvoke
			if resolved.entity.Kind == models.EntityKindAgent {
				edgeKind = models.EdgeKindSpawnsAgent
			}

			span := computeMatchSpan(block, indices[0], indices[1])

			addEdge(models.GraphEdge{
				FromEntityID: entity.ID,
				ToEntityID:   resolved.entity.ID,
				TargetSlug:   resolved.entity.CanonicalName,
				EdgeKind:     edgeKind,
				Origin:       models.EdgeOriginAST,
				Probability:  1.0,
				BlockID:      block.ID,
				LineStart:    span.lineStart,
				LineEnd:      span.lineEnd,
				QuoteText:    span.quoteText,
				SourceSHA256: entity.ContentSHA256,
			})
		}
	}
}

type brokenEdgeChecker struct {
	byID        map[string]models.Entity
	slugIndex   entitySlugIndex
	policies    []models.PolicyRule
	projectRoot string
	edges       []models.GraphEdge
	outgoing    map[string][]int
}

func DetectBrokenEdges(params DetectBrokenEdgesParams) BrokenEdgesResult {
	byID := make(map[string]models.Entity, len(params.Entities))
	for _, entity := range params.Entities {
		byID[entity.ID] = entity
	}

	outEdges := make([]models.GraphEdge, len(params.Edges))
	copy(outEdges, params.Edges)

	outgoing := make(map[string][]int)
	for index, edge := range outEdges {
		if edge.Verdict == models.EdgeVerdictDismissed {
			continue
		}
		if !isDependencyEdgeKind(edge.EdgeKind) {
			continue
		}
		outgoing[edge.FromEntityID] = append(outgoing[edge.FromEntityID], index)
	}

	checker := &brokenEdgeChecker{
		byID:        byID,
		slugIndex:   buildEntitySlugIndex(params.Entities),
		policies:    params.Policies,
		projectRoot: params.ProjectRoot,
		edges:       outEdges,
		outgoing:    outgoing,
	}

	var issues []models.DoctorIssue
	emittedIssue := make(map[string]bool)

	for _, harness := range params.Harnesses {
		for index := range outEdges {
			edge := &outEdges[index]
			if edge.Verdict == models.EdgeVerdictDismissed {
				continue
			}
			if !isDependencyEdgeKind(edge.EdgeKind) {
				continue
			}

			fromEntity, hasFrom := byID[edge.FromEntityID]
			if !hasFrom {
				continue
			}
			fromMode := resolveEffectiveMode(fromEntity, harness, params.Policies, params.ProjectRoot)
			if fromMode == models.VisibilityModeOff {
				continue
			}

			brokenReason := checker.checkDirectTargetBroken(edge, fromEntity.ProjectRoot, harness)
			if brokenReason != "" {
				edge.BrokenInHarnesses = appendUniqueHarness(edge.BrokenInHarnesses, harness.ID)
				issueID := fmt.Sprintf("broken_dep:%s:%s:%s", fromEntity.ID, edge.TargetSlug, harness.ID)
				if !emittedIssue[issueID] {
					emittedIssue[issueID] = true
					issues = append(issues, models.DoctorIssue{
						ID:               issueID,
						Kind:             models.IssueBrokenDependency,
						Severity:         models.IssueSeverityError,
						Title:            fmt.Sprintf("Broken dependency %q -> %q in %s", fromEntity.CanonicalName, edge.TargetSlug, harness.ID),
						Detail:           brokenReason,
						EntityID:         fromEntity.ID,
						EntityName:       fromEntity.CanonicalName,
						DependencyName:   edge.TargetSlug,
						HarnessID:        harness.ID,
						CanonicalPath:    fromEntity.CanonicalPath,
						SuggestedActions: []models.FixAction{models.FixActionEnableDependency},
					})
				}
			}
		}

		for _, entity := range params.Entities {
			if resolveEffectiveMode(entity, harness, params.Policies, params.ProjectRoot) == models.VisibilityModeOff {
				continue
			}
			transitiveBroken := checker.findTransitiveBrokenTarget(entity, harness)
			for _, brokenSlug := range transitiveBroken {
				issueID := fmt.Sprintf("broken_dep:%s:%s:%s", entity.ID, brokenSlug, harness.ID)
				if emittedIssue[issueID] {
					continue
				}
				emittedIssue[issueID] = true
				issues = append(issues, models.DoctorIssue{
					ID:               issueID,
					Kind:             models.IssueBrokenDependency,
					Severity:         models.IssueSeverityError,
					Title:            fmt.Sprintf("Transitive broken dependency %q -> ... -> %q in %s", entity.CanonicalName, brokenSlug, harness.ID),
					Detail:           fmt.Sprintf("transitive dependency %q is off or unavailable in %s", brokenSlug, harness.ID),
					EntityID:         entity.ID,
					EntityName:       entity.CanonicalName,
					DependencyName:   brokenSlug,
					HarnessID:        harness.ID,
					CanonicalPath:    entity.CanonicalPath,
					SuggestedActions: []models.FixAction{models.FixActionEnableDependency},
				})
			}
		}
	}

	return BrokenEdgesResult{
		Edges:  outEdges,
		Issues: issues,
	}
}

func (checker *brokenEdgeChecker) checkDirectTargetBroken(
	edge *models.GraphEdge,
	fromProjectRoot string,
	harness models.HarnessDescriptor,
) string {
	resolved := checker.resolveTargetEntity(edge, fromProjectRoot)
	if !resolved.found {
		return fmt.Sprintf("dependency %q does not exist in catalog", edge.TargetSlug)
	}
	target := resolved.entity
	if !containsEntityKind(harness.SupportedKinds, target.Kind) && !containsEntityKind(harness.ConvertibleKinds, target.Kind) {
		return fmt.Sprintf("dependency %q (%s) is unsupported in %s", target.CanonicalName, target.Kind, harness.ID)
	}
	targetMode := resolveEffectiveMode(target, harness, checker.policies, checker.projectRoot)
	if targetMode == models.VisibilityModeOff {
		return fmt.Sprintf("dependency %q is off in %s", target.CanonicalName, harness.ID)
	}
	return ""
}

func (checker *brokenEdgeChecker) findTransitiveBrokenTarget(
	rootEntity models.Entity,
	harness models.HarnessDescriptor,
) []string {
	visited := map[string]bool{rootEntity.ID: true}
	var queue []models.Entity

	for _, edgeIndex := range checker.outgoing[rootEntity.ID] {
		edge := checker.edges[edgeIndex]
		resolved := checker.resolveTargetEntity(&edge, rootEntity.ProjectRoot)
		if !resolved.found {
			continue
		}
		target := resolved.entity
		if resolveEffectiveMode(target, harness, checker.policies, checker.projectRoot) == models.VisibilityModeOff {
			continue
		}
		if !visited[target.ID] {
			visited[target.ID] = true
			queue = append(queue, target)
		}
	}

	var broken []string
	seenBroken := make(map[string]bool)

	for len(queue) > 0 {
		currentEntity := queue[0]
		queue = queue[1:]

		for _, edgeIndex := range checker.outgoing[currentEntity.ID] {
			edge := checker.edges[edgeIndex]
			resolved := checker.resolveTargetEntity(&edge, currentEntity.ProjectRoot)
			if !resolved.found {
				if !seenBroken[edge.TargetSlug] {
					seenBroken[edge.TargetSlug] = true
					broken = append(broken, edge.TargetSlug)
				}
				continue
			}

			target := resolved.entity
			supported := containsEntityKind(harness.SupportedKinds, target.Kind) || containsEntityKind(harness.ConvertibleKinds, target.Kind)
			mode := resolveEffectiveMode(target, harness, checker.policies, checker.projectRoot)
			if !supported || mode == models.VisibilityModeOff {
				if !seenBroken[target.CanonicalName] {
					seenBroken[target.CanonicalName] = true
					broken = append(broken, target.CanonicalName)
				}
				continue
			}

			if !visited[target.ID] {
				visited[target.ID] = true
				queue = append(queue, target)
			}
		}
	}

	return broken
}

func (checker *brokenEdgeChecker) resolveTargetEntity(edge *models.GraphEdge, fromProjectRoot string) resolvedEntityResult {
	if edge.ToEntityID != "" {
		if target, ok := checker.byID[edge.ToEntityID]; ok {
			return resolvedEntityResult{entity: target, found: true}
		}
	}
	if edge.TargetSlug != "" {
		return checker.slugIndex.resolve(fromProjectRoot, edge.TargetSlug)
	}
	return resolvedEntityResult{}
}

func isDependencyEdgeKind(kind models.EdgeKind) bool {
	switch kind {
	case models.EdgeKindMandatoryInvoke, models.EdgeKindConditionalInvoke, models.EdgeKindSpawnsAgent:
		return true
	default:
		return false
	}
}

func resolveEffectiveMode(
	entity models.Entity,
	harness models.HarnessDescriptor,
	policies []models.PolicyRule,
	projectRoot string,
) models.VisibilityMode {
	if projectRoot != "" {
		for _, rule := range policies {
			if rule.EntityID == entity.ID && rule.HarnessID == harness.ID && rule.Scope == models.PolicyScopeProject && rule.ProjectRoot == projectRoot {
				return rule.DesiredMode
			}
		}
	}

	for _, rule := range policies {
		if rule.EntityID == entity.ID && rule.HarnessID == harness.ID && rule.Scope == models.PolicyScopeGlobal {
			return rule.DesiredMode
		}
	}

	if projectRoot != "" {
		for _, mount := range entity.Mounts {
			if mount.HarnessID == harness.ID && mount.Scope == models.PolicyScopeProject && mount.ProjectRoot == projectRoot && !mount.IsBroken {
				return mount.DetectedMode
			}
		}
	}

	for _, mount := range entity.Mounts {
		if mount.HarnessID == harness.ID && mount.Scope == models.PolicyScopeGlobal && !mount.IsBroken {
			return mount.DetectedMode
		}
	}

	return models.VisibilityModeOff
}

func appendUniqueHarness(list []models.HarnessID, target models.HarnessID) []models.HarnessID {
	for _, existing := range list {
		if existing == target {
			return list
		}
	}
	return append(list, target)
}
