package jev

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

const (
	defaultHTTPTimeoutSeconds = 90
	maxCandidateTargets       = 35
	maxCollisionPairs         = 80
	defaultBatchConcurrency   = 3
	maxDecisionAttempts       = 4
	maxErrorBodyPreviewBytes  = 240
	maxBlockTextRunes         = 900
	maxTotalBlocksPayloadRune = 24000
	edgeConfidenceThreshold   = 0.45
	collisionThreshold        = 0.65
)

var domainTagCriteria = map[string]string{
	"go_backend":          "Go backend services, HTTP APIs, SQLite/databases, concurrency, and Go tooling.",
	"frontend":            "Web UI, React, TypeScript, CSS, design systems, and browser workflows.",
	"git_review":          "Git commits, branches, diffs, pull/merge requests, and code review.",
	"product_planning":    "Product specs, architecture design, task planning, and requirements.",
	"infra_devops":        "Docker, CI/CD, Linux/shell operations, deployments, and observability.",
	"agent_orchestration": "Multi-agent orchestration, subagent delegation, prompts, and harness routing.",
	"general":             "General-purpose utility or cross-domain developer workflow.",
}

var relationCriteria = map[string]string{
	"none":               "No direct invocation, delegation, or workflow dependency on this target.",
	"mandatory_invoke":   "source_entity explicitly requires invoking or running this target.",
	"conditional_invoke": "source_entity conditionally recommends or invokes this target when relevant.",
	"spawns_agent":       "source_entity spawns or delegates work to this subagent.",
	"handoff_partner":    "source_entity hands off state to or coordinates a multi-step flow with this target.",
}

type Client struct {
	httpClient *http.Client
}

type decisionAnswer struct {
	noul          float64
	choice        string
	probabilities map[string]float64
}

type decisionResponse struct {
	answers     map[string]decisionAnswer
	inputTokens int
	costUSD     float64
	rawJSON     string
}

type collisionPair struct {
	key     string
	entityA models.Entity
	entityB models.Entity
	score   int
}

type scoredCandidate struct {
	entity models.Entity
	score  int
}

func NewClient(httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{
			Timeout: defaultHTTPTimeoutSeconds * time.Second,
		}
	}
	return &Client{
		httpClient: httpClient,
	}
}

func (c *Client) AnalyzeEntity(
	ctx context.Context,
	config models.JevConfig,
	input EntityAnalysisInput,
) (EntityAnalysisResult, error) {
	resolvedConfig := applyConfigDefaults(config)
	if strings.TrimSpace(resolvedConfig.APIKey) == "" {
		return EntityAnalysisResult{}, fmt.Errorf("AnalyzeEntity: %w", models.ErrJevNotConfigured)
	}

	selectedCandidates := selectBestCandidates(input.Entity, input.Candidates, maxCandidateTargets)
	candidateByKey := make(map[string]models.Entity, len(selectedCandidates))
	candidateStateList := make([]map[string]any, 0, len(selectedCandidates))

	questions := map[string]any{
		"domain_tag": map[string]any{
			"type":         "choice",
			"instructions": "Classify the primary domain of source_entity.",
			"criteria":     domainTagCriteria,
		},
		"recommend_manual": map[string]any{
			"type":         "noul",
			"instructions": "Probability that source_entity should be set to manual invocation only to avoid accidental triggering.",
		},
	}

	for index, candidate := range selectedCandidates {
		key := fmt.Sprintf("c%d_%s", index, sanitizeQuestionKey(candidate.CanonicalName))
		candidateByKey[key] = candidate
		candidateStateList = append(candidateStateList, map[string]any{
			"key":         key,
			"name":        candidate.CanonicalName,
			"kind":        string(candidate.Kind),
			"description": candidate.Description,
		})
		questions["rel__"+key] = map[string]any{
			"type":         "choice",
			"instructions": fmt.Sprintf("Relationship from source_entity to candidate %s.", candidate.CanonicalName),
			"criteria":     relationCriteria,
		}
	}

	blocksPayload := buildBlocksPayload(input.Entity.Blocks)
	state := map[string]any{
		"source_entity": map[string]any{
			"id":          input.Entity.ID,
			"name":        input.Entity.CanonicalName,
			"kind":        string(input.Entity.Kind),
			"description": input.Entity.Description,
		},
		"document_blocks":   blocksPayload,
		"candidate_targets": candidateStateList,
	}

	pass1, err := c.postDecisions(ctx, resolvedConfig, state, questions)
	if err != nil {
		return EntityAnalysisResult{}, fmt.Errorf("AnalyzeEntity: %w", err)
	}

	domainTag := "general"
	if answer, ok := pass1.answers["domain_tag"]; ok && answer.choice != "" {
		domainTag = answer.choice
	}
	manualProbability := 0.0
	if answer, ok := pass1.answers["recommend_manual"]; ok {
		manualProbability = answer.noul
	}

	edges := make([]models.GraphEdge, 0)
	groundingKeys := make([]string, 0)
	edgeIndexByKey := make(map[string]int)

	for index, candidate := range selectedCandidates {
		key := fmt.Sprintf("c%d_%s", index, sanitizeQuestionKey(candidate.CanonicalName))
		answer, ok := pass1.answers["rel__"+key]
		if !ok || answer.choice == "" || answer.choice == "none" {
			continue
		}
		probabilityNone := answer.probabilities["none"]
		confidence := 1.0 - probabilityNone
		if len(answer.probabilities) == 0 {
			confidence = 1.0
		}
		if confidence < edgeConfidenceThreshold {
			continue
		}
		edgeKind, parseErr := models.ParseEdgeKind(answer.choice)
		if parseErr != nil {
			continue
		}
		edgeID := buildEdgeID(input.Entity.ID, candidate.ID, candidate.CanonicalName, edgeKind)
		if _, duplicate := edgeIndexByKey[edgeID]; duplicate {
			continue
		}
		edgeIndexByKey[key] = len(edges)
		edgeIndexByKey[edgeID] = len(edges)
		edges = append(edges, models.GraphEdge{
			ID:           edgeID,
			FromEntityID: input.Entity.ID,
			ToEntityID:   candidate.ID,
			TargetSlug:   candidate.CanonicalName,
			EdgeKind:     edgeKind,
			Origin:       models.EdgeOriginJev,
			Probability:  confidence,
			SourceSHA256: input.Entity.ContentSHA256,
		})
		groundingKeys = append(groundingKeys, key)
	}

	totalInputTokens := pass1.inputTokens
	totalCostUSD := pass1.costUSD

	if len(groundingKeys) > 0 && len(input.Entity.Blocks) == 1 {
		onlyBlock := input.Entity.Blocks[0]
		for _, key := range groundingKeys {
			edgeIndex := edgeIndexByKey[key]
			edges[edgeIndex].BlockID = onlyBlock.ID
			edges[edgeIndex].LineStart = onlyBlock.LineStart
			edges[edgeIndex].LineEnd = onlyBlock.LineEnd
			edges[edgeIndex].QuoteText = onlyBlock.Text
		}
	} else if len(groundingKeys) > 0 && len(input.Entity.Blocks) > 1 {
		blockCriteria := make(map[string]string, len(input.Entity.Blocks))
		blockByID := make(map[string]models.MarkdownBlock, len(input.Entity.Blocks))
		for _, block := range input.Entity.Blocks {
			blockCriteria[block.ID] = summarizeBlockCriterion(block)
			blockByID[block.ID] = block
		}

		anchorQuestions := make(map[string]any, len(groundingKeys))
		for _, key := range groundingKeys {
			target := candidateByKey[key]
			anchorQuestions["anchor__"+key] = map[string]any{
				"type":         "choice",
				"instructions": fmt.Sprintf("Select the document block ID that best grounds the relationship to %s.", target.CanonicalName),
				"criteria":     blockCriteria,
			}
		}

		groundingState := map[string]any{
			"source_entity": map[string]any{
				"id":   input.Entity.ID,
				"name": input.Entity.CanonicalName,
			},
			"document_blocks": blocksPayload,
		}

		pass1b, groundErr := c.postDecisions(ctx, resolvedConfig, groundingState, anchorQuestions)
		if groundErr != nil {
			return EntityAnalysisResult{}, fmt.Errorf("AnalyzeEntity: %w", groundErr)
		}
		totalInputTokens += pass1b.inputTokens
		totalCostUSD += pass1b.costUSD

		for _, key := range groundingKeys {
			answer, ok := pass1b.answers["anchor__"+key]
			if !ok || answer.choice == "" {
				continue
			}
			block, exists := blockByID[answer.choice]
			if !exists {
				continue
			}
			edgeIndex := edgeIndexByKey[key]
			edges[edgeIndex].BlockID = block.ID
			edges[edgeIndex].LineStart = block.LineStart
			edges[edgeIndex].LineEnd = block.LineEnd
			edges[edgeIndex].QuoteText = block.Text
		}
	}

	catalogEntities := append([]models.Entity{input.Entity}, input.Candidates...)
	return EntityAnalysisResult{
		EntityID:            input.Entity.ID,
		ContentSHA256:       input.Entity.ContentSHA256,
		CatalogHash:         ComputeCatalogHash(catalogEntities),
		DomainTag:           domainTag,
		ManualRecommendProb: manualProbability,
		Edges:               edges,
		InputTokens:         totalInputTokens,
		CostUSD:             totalCostUSD,
		RawResponseJSON:     pass1.rawJSON,
	}, nil
}

func (c *Client) AnalyzeEntitiesBatch(
	ctx context.Context,
	config models.JevConfig,
	inputs []EntityAnalysisInput,
) ([]EntityAnalysisResult, error) {
	if len(inputs) == 0 {
		return nil, nil
	}
	results := make([]EntityAnalysisResult, len(inputs))
	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(defaultBatchConcurrency)

	for index, input := range inputs {
		group.Go(func() error {
			result, err := c.AnalyzeEntity(groupCtx, config, input)
			if err != nil {
				return err
			}
			results[index] = result
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		return nil, fmt.Errorf("AnalyzeEntitiesBatch: %w", err)
	}
	return results, nil
}

func (c *Client) AnalyzeCollisions(
	ctx context.Context,
	config models.JevConfig,
	autoSkills []models.Entity,
) (CollisionAnalysisResult, error) {
	resolvedConfig := applyConfigDefaults(config)
	if strings.TrimSpace(resolvedConfig.APIKey) == "" {
		return CollisionAnalysisResult{}, fmt.Errorf("AnalyzeCollisions: %w", models.ErrJevNotConfigured)
	}
	pairs := selectCollisionPairs(autoSkills, maxCollisionPairs)
	if len(pairs) == 0 {
		return CollisionAnalysisResult{}, nil
	}

	skillsPayload := make([]map[string]any, 0, len(autoSkills))
	for _, skill := range autoSkills {
		skillsPayload = append(skillsPayload, map[string]any{
			"id":          skill.ID,
			"name":        skill.CanonicalName,
			"domain":      skill.DomainTag,
			"description": skill.Description,
		})
	}

	questions := make(map[string]any, len(pairs))
	for index, pair := range pairs {
		questionKey := fmt.Sprintf(
			"overlap__p%d_%s__%s",
			index,
			sanitizeQuestionKey(pair.entityA.CanonicalName),
			sanitizeQuestionKey(pair.entityB.CanonicalName),
		)
		questions[questionKey] = map[string]any{
			"type":         "noul",
			"instructions": fmt.Sprintf("Probability that auto-invoked skills %s and %s have overlapping triggers that cause collision.", pair.entityA.CanonicalName, pair.entityB.CanonicalName),
		}
	}

	state := map[string]any{
		"auto_skills": skillsPayload,
	}

	response, err := c.postDecisions(ctx, resolvedConfig, state, questions)
	if err != nil {
		return CollisionAnalysisResult{}, fmt.Errorf("AnalyzeCollisions: %w", err)
	}

	now := time.Now().UTC()
	collisions := make([]models.JevCollisionRecord, 0)
	for index, pair := range pairs {
		questionKey := fmt.Sprintf(
			"overlap__p%d_%s__%s",
			index,
			sanitizeQuestionKey(pair.entityA.CanonicalName),
			sanitizeQuestionKey(pair.entityB.CanonicalName),
		)
		answer, ok := response.answers[questionKey]
		if !ok || answer.noul < collisionThreshold {
			continue
		}
		collisions = append(collisions, models.JevCollisionRecord{
			PairKey:     pair.key,
			EntityAID:   pair.entityA.ID,
			EntityBID:   pair.entityB.ID,
			Probability: answer.noul,
			AnalyzedAt:  now,
		})
	}

	sort.SliceStable(collisions, func(i int, j int) bool {
		if collisions[i].Probability != collisions[j].Probability {
			return collisions[i].Probability > collisions[j].Probability
		}
		return collisions[i].PairKey < collisions[j].PairKey
	})
	return CollisionAnalysisResult{
		Records:     collisions,
		InputTokens: response.inputTokens,
		CostUSD:     response.costUSD,
	}, nil
}

func (c *Client) postDecisions(
	ctx context.Context,
	config models.JevConfig,
	state map[string]any,
	questions map[string]any,
) (decisionResponse, error) {
	payload := map[string]any{
		"model":     config.Model,
		"state":     state,
		"questions": questions,
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return decisionResponse{}, fmt.Errorf("postDecisions: %w", err)
	}

	for attempt := 1; attempt <= maxDecisionAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return decisionResponse{}, fmt.Errorf("postDecisions: %w", err)
		}
		request, reqErr := http.NewRequestWithContext(ctx, http.MethodPost, config.BaseURL, bytes.NewReader(bodyBytes))
		if reqErr != nil {
			return decisionResponse{}, fmt.Errorf("postDecisions: %w", reqErr)
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", "Bearer "+config.APIKey)

		response, doErr := c.httpClient.Do(request)
		if doErr != nil {
			if ctx.Err() != nil {
				return decisionResponse{}, fmt.Errorf("postDecisions: %w", ctx.Err())
			}
			if attempt < maxDecisionAttempts {
				if sleepErr := sleepWithContext(ctx, backoffDelay(attempt, "")); sleepErr != nil {
					return decisionResponse{}, fmt.Errorf("postDecisions: %w", sleepErr)
				}
				continue
			}
			return decisionResponse{}, fmt.Errorf("postDecisions: %w: %w", models.ErrJevUpstream, doErr)
		}

		rawBody, readErr := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if readErr != nil {
			if attempt < maxDecisionAttempts && ctx.Err() == nil {
				if sleepErr := sleepWithContext(ctx, backoffDelay(attempt, "")); sleepErr != nil {
					return decisionResponse{}, fmt.Errorf("postDecisions: %w", sleepErr)
				}
				continue
			}
			return decisionResponse{}, fmt.Errorf("postDecisions: %w: %w", models.ErrJevUpstream, readErr)
		}

		if response.StatusCode >= 200 && response.StatusCode < 300 {
			parsed, parseErr := parseDecisionResponseBody(rawBody)
			if parseErr != nil {
				return decisionResponse{}, fmt.Errorf("postDecisions: %w", parseErr)
			}
			return parsed, nil
		}

		if isRetryableStatusCode(response.StatusCode) && attempt < maxDecisionAttempts {
			retryHeader := response.Header.Get("Retry-After")
			if sleepErr := sleepWithContext(ctx, backoffDelay(attempt, retryHeader)); sleepErr != nil {
				return decisionResponse{}, fmt.Errorf("postDecisions: %w", sleepErr)
			}
			continue
		}

		preview := strings.TrimSpace(string(rawBody))
		if len(preview) > maxErrorBodyPreviewBytes {
			preview = preview[:maxErrorBodyPreviewBytes] + "..."
		}
		return decisionResponse{}, fmt.Errorf(
			"postDecisions: %w: status %d: %s",
			models.ErrJevUpstream,
			response.StatusCode,
			preview,
		)
	}
	return decisionResponse{}, fmt.Errorf("postDecisions: %w: exhausted retries", models.ErrJevUpstream)
}

func parseDecisionResponseBody(rawBody []byte) (decisionResponse, error) {
	root := make(map[string]any)
	if err := json.Unmarshal(rawBody, &root); err != nil {
		return decisionResponse{}, fmt.Errorf("parseDecisionResponseBody: %w", err)
	}

	answersRaw, ok := root["answers"].(map[string]any)
	if !ok {
		answersRaw, _ = root["decisions"].(map[string]any)
	}

	answers := make(map[string]decisionAnswer, len(answersRaw))
	for key, rawValue := range answersRaw {
		valueMap, isMap := rawValue.(map[string]any)
		if !isMap {
			continue
		}
		answer := decisionAnswer{
			probabilities: make(map[string]float64),
		}
		if noulValue, hasNoul := valueMap["noul"].(float64); hasNoul {
			answer.noul = noulValue
		}
		if choiceValue, hasChoice := valueMap["choice"].(string); hasChoice {
			answer.choice = choiceValue
		}
		if probabilitiesMap, hasProbabilities := valueMap["probabilities"].(map[string]any); hasProbabilities {
			for probabilityKey, probabilityRaw := range probabilitiesMap {
				if probabilityValue, isNumber := probabilityRaw.(float64); isNumber {
					answer.probabilities[probabilityKey] = probabilityValue
				}
			}
		}
		answers[key] = answer
	}

	inputTokens := 0
	costUSD := 0.0
	if usageMap, hasUsage := root["usage"].(map[string]any); hasUsage {
		if tokens, isNumber := usageMap["input_tokens"].(float64); isNumber {
			inputTokens = int(tokens)
		}
		if cost, isNumber := usageMap["cost"].(float64); isNumber {
			costUSD = cost
		}
	}

	return decisionResponse{
		answers:     answers,
		inputTokens: inputTokens,
		costUSD:     costUSD,
		rawJSON:     string(rawBody),
	}, nil
}

func summarizeBlockCriterion(block models.MarkdownBlock) string {
	const maxSnippetRunes = 140
	snippet := strings.Join(strings.Fields(block.Text), " ")
	runes := []rune(snippet)
	if len(runes) > maxSnippetRunes {
		snippet = string(runes[:maxSnippetRunes]) + "..."
	}
	heading := strings.TrimSpace(block.Heading)
	switch {
	case heading != "" && snippet != "":
		return fmt.Sprintf("Lines %d-%d (%s): %s", block.LineStart, block.LineEnd, heading, snippet)
	case snippet != "":
		return fmt.Sprintf("Lines %d-%d: %s", block.LineStart, block.LineEnd, snippet)
	case heading != "":
		return fmt.Sprintf("Lines %d-%d (%s)", block.LineStart, block.LineEnd, heading)
	default:
		return fmt.Sprintf("Document block %s (lines %d-%d)", block.ID, block.LineStart, block.LineEnd)
	}
}

func buildBlocksPayload(blocks []models.MarkdownBlock) []map[string]any {
	result := make([]map[string]any, 0, len(blocks))
	usedRunes := 0
	for _, block := range blocks {
		text := strings.TrimSpace(block.Text)
		runes := []rune(text)
		remaining := max(maxTotalBlocksPayloadRune-usedRunes, 0)
		limit := min(maxBlockTextRunes, remaining)
		switch {
		case limit == 0:
			text = ""
		case len(runes) > limit:
			text = string(runes[:limit]) + "..."
			usedRunes += limit
		default:
			usedRunes += len(runes)
		}
		result = append(result, map[string]any{
			"id":         block.ID,
			"line_start": block.LineStart,
			"line_end":   block.LineEnd,
			"heading":    block.Heading,
			"text":       text,
		})
	}
	return result
}

func selectBestCandidates(source models.Entity, candidates []models.Entity, limit int) []models.Entity {
	sourceTokens := tokenizeText(source.CanonicalName + " " + source.Description)
	for _, block := range source.Blocks {
		for token := range tokenizeText(block.Text) {
			sourceTokens[token] = struct{}{}
		}
	}

	scored := make([]scoredCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.ID == source.ID || candidate.CanonicalName == source.CanonicalName {
			continue
		}
		if candidate.ProjectRoot != "" && candidate.ProjectRoot != source.ProjectRoot {
			continue
		}
		score := 0
		if candidate.Kind == models.EntityKindAgent {
			score += 3
		}
		candidateTokens := tokenizeText(candidate.CanonicalName + " " + candidate.Description)
		for token := range candidateTokens {
			if _, exists := sourceTokens[token]; exists {
				score += 2
			}
		}
		if strings.Contains(strings.ToLower(source.Description), strings.ToLower(candidate.CanonicalName)) {
			score += 5
		}
		scored = append(scored, scoredCandidate{entity: candidate, score: score})
	}

	sort.SliceStable(scored, func(i int, j int) bool {
		if scored[i].score != scored[j].score {
			return scored[i].score > scored[j].score
		}
		return scored[i].entity.CanonicalName < scored[j].entity.CanonicalName
	})

	if len(scored) > limit {
		scored = scored[:limit]
	}
	result := make([]models.Entity, 0, len(scored))
	for _, item := range scored {
		result = append(result, item.entity)
	}
	return result
}

func selectCollisionPairs(autoSkills []models.Entity, limit int) []collisionPair {
	if len(autoSkills) < 2 {
		return nil
	}
	tokensByIndex := make([]map[string]struct{}, len(autoSkills))
	for index, skill := range autoSkills {
		tokensByIndex[index] = tokenizeText(skill.CanonicalName + " " + skill.Description)
	}

	pairs := make([]collisionPair, 0)
	for left := 0; left < len(autoSkills); left++ {
		for right := left + 1; right < len(autoSkills); right++ {
			skillA := autoSkills[left]
			skillB := autoSkills[right]
			score := 0
			if skillA.DomainTag != "" && skillA.DomainTag == skillB.DomainTag {
				score += 2
			}
			for token := range tokensByIndex[left] {
				if _, exists := tokensByIndex[right][token]; exists {
					score++
				}
			}
			if score == 0 {
				continue
			}
			pairKey := skillA.CanonicalName + "::" + skillB.CanonicalName
			if skillB.CanonicalName < skillA.CanonicalName {
				pairKey = skillB.CanonicalName + "::" + skillA.CanonicalName
			}
			pairs = append(pairs, collisionPair{
				key:     pairKey,
				entityA: skillA,
				entityB: skillB,
				score:   score,
			})
		}
	}

	sort.SliceStable(pairs, func(i int, j int) bool {
		if pairs[i].score != pairs[j].score {
			return pairs[i].score > pairs[j].score
		}
		return pairs[i].key < pairs[j].key
	})
	if len(pairs) > limit {
		pairs = pairs[:limit]
	}
	return pairs
}

func tokenizeText(text string) map[string]struct{} {
	tokens := make(map[string]struct{})
	fields := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		isLower := r >= 'a' && r <= 'z'
		isDigit := r >= '0' && r <= '9'
		return !isLower && !isDigit
	})
	for _, field := range fields {
		if len(field) >= 3 {
			tokens[field] = struct{}{}
		}
	}
	return tokens
}

func sanitizeQuestionKey(name string) string {
	var builder strings.Builder
	for _, r := range strings.ToLower(name) {
		isLower := r >= 'a' && r <= 'z'
		isDigit := r >= '0' && r <= '9'
		switch {
		case isLower || isDigit:
			builder.WriteRune(r)
		default:
			builder.WriteRune('_')
		}
	}
	return builder.String()
}

func buildEdgeID(fromEntityID, toEntityID, targetSlug string, edgeKind models.EdgeKind) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%s|%s", fromEntityID, toEntityID, targetSlug, edgeKind)))
	return "edge:jev:" + hex.EncodeToString(sum[:8])
}

func RebindEdgesForEntity(fromEntityID, sourceSHA256 string, edges []models.GraphEdge) []models.GraphEdge {
	if len(edges) == 0 {
		return nil
	}
	rebound := make([]models.GraphEdge, 0, len(edges))
	seen := make(map[string]struct{}, len(edges))
	for _, edge := range edges {
		edge.FromEntityID = fromEntityID
		edge.Origin = models.EdgeOriginJev
		if sourceSHA256 != "" {
			edge.SourceSHA256 = sourceSHA256
		}
		edge.ID = buildEdgeID(fromEntityID, edge.ToEntityID, edge.TargetSlug, edge.EdgeKind)
		if _, exists := seen[edge.ID]; exists {
			continue
		}
		seen[edge.ID] = struct{}{}
		rebound = append(rebound, edge)
	}
	return rebound
}

func isRetryableStatusCode(statusCode int) bool {
	return statusCode == http.StatusTooManyRequests ||
		statusCode == http.StatusRequestTimeout ||
		statusCode >= http.StatusInternalServerError
}

func backoffDelay(attempt int, retryAfterHeader string) time.Duration {
	if trimmed := strings.TrimSpace(retryAfterHeader); trimmed != "" {
		if seconds, err := strconv.Atoi(trimmed); err == nil && seconds > 0 && seconds <= 30 {
			return time.Duration(seconds) * time.Second
		}
	}
	shift := min(max(attempt-1, 0), 3)
	return time.Duration(1<<shift) * time.Second
}

func sleepWithContext(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
