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

type edgeDedupKey struct {
	fromEntityID string
	targetSlug   string
	edgeKind     models.EdgeKind
}

func BuildASTEdges(entities []models.Entity, overrides []models.EdgeOverride) []models.GraphEdge {
	bySlug := make(map[string]models.Entity, len(entities))
	byPath := make(map[string]models.Entity, len(entities))
	for _, entity := range entities {
		if entity.CanonicalName != "" {
			bySlug[entity.CanonicalName] = entity
		}
		if entity.CanonicalPath != "" {
			byPath[filepath.Clean(entity.CanonicalPath)] = entity
		}
	}

	overrideMap := make(map[edgeDedupKey]models.EdgeVerdict, len(overrides))
	for _, ov := range overrides {
		key := edgeDedupKey{
			fromEntityID: ov.FromEntityID,
			targetSlug:   ov.TargetSlug,
			edgeKind:     ov.EdgeKind,
		}
		overrideMap[key] = ov.Verdict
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
			if target, ok := bySlug[trimmed]; ok {
				toID = target.ID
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
			extractMentionEdges(entity, block, bySlug, addEdge)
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
	matches := markdownLinkPattern.FindAllStringSubmatch(block.Text, -1)
	baseDir := filepath.Dir(entity.CanonicalPath)

	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		rawTarget := strings.TrimSpace(match[1])
		if rawTarget == "" || strings.HasPrefix(rawTarget, "http://") || strings.HasPrefix(rawTarget, "https://") || strings.HasPrefix(rawTarget, "#") {
			continue
		}

		cleanTarget := strings.Split(rawTarget, "#")[0]
		if cleanTarget == "" {
			continue
		}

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
					LineStart:    block.LineStart,
					LineEnd:      block.LineEnd,
					QuoteText:    match[0],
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
				LineStart:    block.LineStart,
				LineEnd:      block.LineEnd,
				QuoteText:    match[0],
				SourceSHA256: entity.ContentSHA256,
			})
		}
	}
}

func extractMentionEdges(
	entity models.Entity,
	block models.MarkdownBlock,
	bySlug map[string]models.Entity,
	addEdge func(models.GraphEdge),
) {
	patterns := []*regexp.Regexp{backtickPattern, slashSkillPattern, dollarSlugPattern}
	for _, pattern := range patterns {
		matches := pattern.FindAllStringSubmatch(block.Text, -1)
		for _, match := range matches {
			if len(match) < 2 {
				continue
			}
			slug := strings.TrimSpace(match[1])
			if slug == "" || slug == entity.CanonicalName {
				continue
			}
			target, ok := bySlug[slug]
			if !ok || target.ID == entity.ID {
				continue
			}

			edgeKind := models.EdgeKindConditionalInvoke
			if target.Kind == models.EntityKindAgent {
				edgeKind = models.EdgeKindSpawnsAgent
			}

			addEdge(models.GraphEdge{
				FromEntityID: entity.ID,
				ToEntityID:   target.ID,
				TargetSlug:   target.CanonicalName,
				EdgeKind:     edgeKind,
				Origin:       models.EdgeOriginAST,
				Probability:  1.0,
				BlockID:      block.ID,
				LineStart:    block.LineStart,
				LineEnd:      block.LineEnd,
				QuoteText:    match[0],
				SourceSHA256: entity.ContentSHA256,
			})
		}
	}
}

func DetectBrokenEdges(
	entities []models.Entity,
	edges []models.GraphEdge,
	policies []models.PolicyRule,
	harnesses []models.HarnessDescriptor,
	projectRoot string,
) ([]models.GraphEdge, []models.DoctorIssue) {
	byID := make(map[string]models.Entity, len(entities))
	bySlug := make(map[string]models.Entity, len(entities))
	for _, entity := range entities {
		byID[entity.ID] = entity
		if entity.CanonicalName != "" {
			bySlug[entity.CanonicalName] = entity
		}
	}

	outEdges := make([]models.GraphEdge, len(edges))
	copy(outEdges, edges)

	var issues []models.DoctorIssue
	emittedIssue := make(map[string]bool)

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

	for _, harness := range harnesses {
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
			fromMode := resolveEffectiveMode(fromEntity, harness, policies, projectRoot)
			if fromMode == models.VisibilityModeOff {
				continue
			}

			brokenReason := checkDirectTargetBroken(edge, byID, bySlug, harness, policies, projectRoot)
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

		for _, entity := range entities {
			if resolveEffectiveMode(entity, harness, policies, projectRoot) == models.VisibilityModeOff {
				continue
			}
			transitiveBroken := findTransitiveBrokenTarget(entity.ID, harness, outEdges, outgoing, byID, bySlug, policies, projectRoot)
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

	return outEdges, issues
}

func checkDirectTargetBroken(
	edge *models.GraphEdge,
	byID map[string]models.Entity,
	bySlug map[string]models.Entity,
	harness models.HarnessDescriptor,
	policies []models.PolicyRule,
	projectRoot string,
) string {
	target, found := resolveTargetEntity(edge, byID, bySlug)
	if !found {
		return fmt.Sprintf("dependency %q does not exist in catalog", edge.TargetSlug)
	}
	if !containsEntityKind(harness.SupportedKinds, target.Kind) && !containsEntityKind(harness.ConvertibleKinds, target.Kind) {
		return fmt.Sprintf("dependency %q (%s) is unsupported in %s", target.CanonicalName, target.Kind, harness.ID)
	}
	targetMode := resolveEffectiveMode(target, harness, policies, projectRoot)
	if targetMode == models.VisibilityModeOff {
		return fmt.Sprintf("dependency %q is off in %s", target.CanonicalName, harness.ID)
	}
	return ""
}

func findTransitiveBrokenTarget(
	rootID string,
	harness models.HarnessDescriptor,
	edges []models.GraphEdge,
	outgoing map[string][]int,
	byID map[string]models.Entity,
	bySlug map[string]models.Entity,
	policies []models.PolicyRule,
	projectRoot string,
) []string {
	visited := map[string]bool{rootID: true}
	queue := []string{}

	for _, edgeIdx := range outgoing[rootID] {
		edge := edges[edgeIdx]
		target, found := resolveTargetEntity(&edge, byID, bySlug)
		if !found {
			continue
		}
		if resolveEffectiveMode(target, harness, policies, projectRoot) == models.VisibilityModeOff {
			continue
		}
		if !visited[target.ID] {
			visited[target.ID] = true
			queue = append(queue, target.ID)
		}
	}

	var broken []string
	seenBroken := make(map[string]bool)

	for len(queue) > 0 {
		currentID := queue[0]
		queue = queue[1:]

		for _, edgeIdx := range outgoing[currentID] {
			edge := edges[edgeIdx]
			target, found := resolveTargetEntity(&edge, byID, bySlug)
			if !found {
				if !seenBroken[edge.TargetSlug] {
					seenBroken[edge.TargetSlug] = true
					broken = append(broken, edge.TargetSlug)
				}
				continue
			}

			supported := containsEntityKind(harness.SupportedKinds, target.Kind) || containsEntityKind(harness.ConvertibleKinds, target.Kind)
			mode := resolveEffectiveMode(target, harness, policies, projectRoot)
			if !supported || mode == models.VisibilityModeOff {
				if !seenBroken[target.CanonicalName] {
					seenBroken[target.CanonicalName] = true
					broken = append(broken, target.CanonicalName)
				}
				continue
			}

			if !visited[target.ID] {
				visited[target.ID] = true
				queue = append(queue, target.ID)
			}
		}
	}

	return broken
}

func resolveTargetEntity(edge *models.GraphEdge, byID, bySlug map[string]models.Entity) (models.Entity, bool) {
	if edge.ToEntityID != "" {
		if target, ok := byID[edge.ToEntityID]; ok {
			return target, true
		}
	}
	if edge.TargetSlug != "" {
		if target, ok := bySlug[edge.TargetSlug]; ok {
			return target, true
		}
	}
	return models.Entity{}, false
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
