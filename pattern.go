package main

import "strings"

func Normalize(text string) string {
	result := strings.ToUpper(strings.TrimSpace(text))

	punctuation := []string{".", ",", "!", "?", ";", ":", "'", "\"", "-", "(", ")", "[", "]", "{", "}"}
	for _, p := range punctuation {
		result = strings.ReplaceAll(result, p, "")
	}

	for strings.Contains(result, "  ") {
		result = strings.ReplaceAll(result, "  ", " ")
	}

	return strings.TrimSpace(result)
}

// Match Result holds pattern match info
type MatchResult struct {
	Matched bool
	Stars []string // Captured wildcard values
	Score int // Priority Score (match sorting)
}

func PatternMatch(pattern, input string) MatchResult {
	patternWords := strings.Fields(pattern)
	inputWords := strings.Fields(input)

	result := MatchResult{
		Matched: false,
		Stars: make([]string, 0),
		Score: 0,
	}

	// Per-Word Scoring Logic
	score := 0

	for _, word := range patternWords {
		switch {
		case strings.HasPrefix(word, "$"):
			score += 10 // Highest Priority
		case word == "#":
			score += 8
		case word == "_":
			score += 6
		case word == "^":
			score += 2
		case word == "*":
			score += 1 // Lowest priority
		default:
			score += 4 // Normal word priority
		}
	}
	result.Score = score
	
	matched, stars := matchWords(patternWords, inputWords)
	if matched {
		result.Matched = true
		result.Stars = stars
	} else {
		result.Score = -1
	}

	return result
}

// matchWords recursively matches pattern words against input words
func matchWords (pattern, input []string) (bool, []string) {
	if len(pattern) == 0 {
		return len(input) == 0, []string{}
	}

	currentPattern := pattern[0]
	wordToMatch := currentPattern

	if strings.HasPrefix(currentPattern, "$") {
		wordToMatch = currentPattern[1:]
	}

	if currentPattern == "_" || currentPattern == "*" {
		// match ONE or MORE words
		if len(input) == 0 {
			return false, nil
		}
		for i := 1; i <= len(input); i++ {
			if matched, remainingStars := matchWords(pattern[1:], input[i:]); matched {
				captured := strings.Join(input[:i], " ")
				return true, append([]string{captured}, remainingStars...)
			}
		}
	} else if currentPattern == "^" || currentPattern == "#" {
		for i := 0; i <= len(input); i++ {
			if matched, remainingStars := matchWords(pattern[1:], input[i:]); matched {
				captured := strings.Join(input[:i], " ")
				return true, append([]string{captured}, remainingStars...)
			}
		}
	}

	// Exact Word Match
	if len(input) > 0 && wordToMatch == input[0] {
		return matchWords(pattern[1:], input[1:])
	}

	return false, []string{}
}

func CleanWhitespace(text string) string {
	// Replace newlines and tabs with spaces
	result := strings.ReplaceAll(text, "\n", " ")
	result = strings.ReplaceAll(result, "\t", " ")

	for strings.Contains(result, "  ") {
		result = strings.ReplaceAll(result, "  ", " ")
	}

	return strings.TrimSpace(result)
}
