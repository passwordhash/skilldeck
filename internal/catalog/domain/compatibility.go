package domain

import (
	"fmt"
	"sort"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

var trackedCompatibilityFields = []string{
	"omitClaudeMd",
	"inheritSkills",
	"defaultContext",
	"inheritProjectContext",
	"systemPromptMode",
	"completionGuard",
	"async",
	"maxSubagentDepth",
	"excludeTools",
	"skills",
	"disable-model-invocation",
	"argument-hint",
}

func EvaluateCompatibility(entity models.Entity, descriptors []models.HarnessDescriptor) map[models.HarnessID]models.CompatibilityReport {
	reports := make(map[models.HarnessID]models.CompatibilityReport, len(descriptors))
	presentFields := collectPresentFields(entity.Frontmatter)

	for _, descriptor := range descriptors {
		report := models.CompatibilityReport{
			HarnessID: descriptor.ID,
		}

		nativeKind := containsEntityKind(descriptor.SupportedKinds, entity.Kind)
		convertibleKind := containsEntityKind(descriptor.ConvertibleKinds, entity.Kind)

		if !nativeKind && !convertibleKind {
			report.Status = models.CompatibilityUnsupported
			report.Notes = append(report.Notes, fmt.Sprintf("kind %q is not supported by %s", entity.Kind, descriptor.ID))
			reports[descriptor.ID] = report
			continue
		}

		partition := partitionFieldsForHarness(descriptor.ID, presentFields)
		report.SupportedFields = partition.supported
		report.UnsupportedFields = partition.unsupported

		if entity.Frontmatter.DisableModelInvocation {
			if !supportsVisibilityMode(descriptor.SupportedModes[entity.Kind], models.VisibilityModeManual) {
				report.Notes = append(report.Notes, "manual visibility mode is not supported for this entity kind")
			}
		}

		switch {
		case !nativeKind && convertibleKind:
			report.Status = models.CompatibilityConvertible
			report.CanProjectConvert = true
			report.Notes = append(report.Notes, fmt.Sprintf("kind %q requires conversion for %s", entity.Kind, descriptor.ID))
		case len(partition.unsupported) > 0:
			report.Status = models.CompatibilityPartial
			report.Notes = append(report.Notes, fmt.Sprintf("%d frontmatter field(s) are not natively supported", len(partition.unsupported)))
		default:
			report.Status = models.CompatibilityNative
		}

		reports[descriptor.ID] = report
	}

	return reports
}

func collectPresentFields(meta models.FrontmatterMeta) []string {
	seen := make(map[string]bool)
	for _, field := range trackedCompatibilityFields {
		if _, ok := meta.RawFields[field]; ok {
			seen[field] = true
		}
	}
	if len(meta.Skills) > 0 {
		seen["skills"] = true
	}
	if len(meta.ExcludeTools) > 0 {
		seen["excludeTools"] = true
	}
	if meta.DisableModelInvocation {
		seen["disable-model-invocation"] = true
	}
	if meta.ArgumentHint != "" {
		seen["argument-hint"] = true
	}

	out := make([]string, 0, len(seen))
	for field := range seen {
		out = append(out, field)
	}
	sort.Strings(out)
	return out
}

type fieldPartition struct {
	supported   []string
	unsupported []string
}

func partitionFieldsForHarness(harnessID models.HarnessID, fields []string) fieldPartition {
	var partition fieldPartition
	for _, field := range fields {
		if isFieldSupportedByHarness(harnessID, field) {
			partition.supported = append(partition.supported, field)
			continue
		}
		partition.unsupported = append(partition.unsupported, field)
	}
	return partition
}

func isFieldSupportedByHarness(harnessID models.HarnessID, field string) bool {
	switch harnessID {
	case models.HarnessPi:
		return true
	case models.HarnessCodex, models.HarnessAntigravity:
		switch field {
		case "skills", "disable-model-invocation", "argument-hint":
			return true
		default:
			return false
		}
	default:
		switch field {
		case "skills", "disable-model-invocation", "argument-hint":
			return true
		default:
			return false
		}
	}
}

func containsEntityKind(kinds []models.EntityKind, target models.EntityKind) bool {
	for _, kind := range kinds {
		if kind == target {
			return true
		}
	}
	return false
}

func supportsVisibilityMode(modes []models.VisibilityMode, target models.VisibilityMode) bool {
	for _, mode := range modes {
		if mode == target {
			return true
		}
	}
	return false
}
