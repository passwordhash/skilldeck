package domain

import (
	"fmt"
	"strings"
)

type diffOpKind string

const (
	diffOpEqual  diffOpKind = "equal"
	diffOpDelete diffOpKind = "delete"
	diffOpInsert diffOpKind = "insert"
)

type diffOp struct {
	kind  diffOpKind
	lineA int
	lineB int
	text  string
}

func UnifiedLineDiff(labelA, textA, labelB, textB string) string {
	if textA == textB {
		return ""
	}

	linesA := splitDiffLines(textA)
	linesB := splitDiffLines(textB)
	ops := computeLineDiffOps(linesA, linesB)

	const contextLines = 3
	type hunkRange struct {
		start int
		end   int
	}

	var ranges []hunkRange
	for index, op := range ops {
		if op.kind == diffOpEqual {
			continue
		}
		start := index - contextLines
		if start < 0 {
			start = 0
		}
		end := index + contextLines + 1
		if end > len(ops) {
			end = len(ops)
		}
		if len(ranges) > 0 && start <= ranges[len(ranges)-1].end {
			ranges[len(ranges)-1].end = end
			continue
		}
		ranges = append(ranges, hunkRange{start: start, end: end})
	}

	if len(ranges) == 0 {
		return ""
	}

	var builder strings.Builder
	fmt.Fprintf(&builder, "--- %s\n", labelA)
	fmt.Fprintf(&builder, "+++ %s\n", labelB)

	for _, diffRange := range ranges {
		measurement := measureHunk(ops[diffRange.start:diffRange.end])
		fmt.Fprintf(&builder, "@@ -%d,%d +%d,%d @@\n", measurement.startA, measurement.countA, measurement.startB, measurement.countB)
		for _, op := range ops[diffRange.start:diffRange.end] {
			switch op.kind {
			case diffOpEqual:
				fmt.Fprintf(&builder, " %s\n", op.text)
			case diffOpDelete:
				fmt.Fprintf(&builder, "-%s\n", op.text)
			case diffOpInsert:
				fmt.Fprintf(&builder, "+%s\n", op.text)
			}
		}
	}

	return builder.String()
}

func splitDiffLines(text string) []string {
	if text == "" {
		return nil
	}
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	trimmed := strings.TrimSuffix(normalized, "\n")
	return strings.Split(trimmed, "\n")
}

func computeLineDiffOps(linesA, linesB []string) []diffOp {
	lenA := len(linesA)
	lenB := len(linesB)
	dp := make([][]int, lenA+1)
	for i := range dp {
		dp[i] = make([]int, lenB+1)
	}

	for i := lenA - 1; i >= 0; i-- {
		for j := lenB - 1; j >= 0; j-- {
			if linesA[i] == linesB[j] {
				dp[i][j] = dp[i+1][j+1] + 1
				continue
			}
			if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
				continue
			}
			dp[i][j] = dp[i][j+1]
		}
	}

	var ops []diffOp
	i, j := 0, 0
	for i < lenA || j < lenB {
		switch {
		case i < lenA && j < lenB && linesA[i] == linesB[j]:
			ops = append(ops, diffOp{kind: diffOpEqual, lineA: i + 1, lineB: j + 1, text: linesA[i]})
			i++
			j++
		case i < lenA && (j == lenB || dp[i+1][j] >= dp[i][j+1]):
			ops = append(ops, diffOp{kind: diffOpDelete, lineA: i + 1, lineB: j + 1, text: linesA[i]})
			i++
		default:
			ops = append(ops, diffOp{kind: diffOpInsert, lineA: i + 1, lineB: j + 1, text: linesB[j]})
			j++
		}
	}
	return ops
}

type hunkMeasurement struct {
	startA int
	countA int
	startB int
	countB int
}

func measureHunk(ops []diffOp) hunkMeasurement {
	startA := 0
	startB := 0
	countA := 0
	countB := 0

	for _, op := range ops {
		switch op.kind {
		case diffOpEqual:
			if startA == 0 {
				startA = op.lineA
			}
			if startB == 0 {
				startB = op.lineB
			}
			countA++
			countB++
		case diffOpDelete:
			if startA == 0 {
				startA = op.lineA
			}
			if startB == 0 {
				startB = op.lineB
			}
			countA++
		case diffOpInsert:
			if startA == 0 {
				startA = op.lineA
			}
			if startB == 0 {
				startB = op.lineB
			}
			countB++
		}
	}

	if countA == 0 && startA > 0 {
		startA--
	}
	if countB == 0 && startB > 0 {
		startB--
	}
	return hunkMeasurement{
		startA: startA,
		countA: countA,
		startB: startB,
		countB: countB,
	}
}
