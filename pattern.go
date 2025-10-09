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

	//calc base score (higher == better match)
	// Exact matches score highest
	result.Score = len(patternWords) * 1000

	matched, stars := matchWords(patternWords, inputWords)
	if matched {
		result.Matched = true
		result.Stars = stars

		// Adjust score based on wildcards
		for _, word := range patternWords {
			if word == "_" {
				result.Score -= 100 // _ has lower priority
			} else if word == "*" {
				result.Score -= 200 // * has lowest priority
			}
		}
	}

	return result
}

// matchWords recursively matches pattern words against input words
func matchWords (pattern, input []string) (bool, []string) {
	stars := make([]string, 0)

	// Base cases
	if len(pattern) == 0 && len(input) == 0 {
		return true, stars
	}
	if len(pattern) == 0 {
		return false, stars
	}

	currentPattern := pattern[0]

	// Handle Wildcards
	if currentPattern == "*" || currentPattern == "_" {
		// attempt matching wildcard with 0 or more words
		for i := 0; i <= len(input); i++ {
			if matched, remainingStars := matchWords(pattern[1:], input[i:]); matched {
				// Capture wildcard value
				captured := strings.Join(input[:i], " ")
				return true, append([]string{captured}, remainingStars...)
			}
		}
		return false, stars
	}

	// Exact word match
	if len(input) > 0 && currentPattern == input[0] {
		return matchWords(pattern[1:], input[1:])
	}

	return false, stars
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
