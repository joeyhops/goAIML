package main

import (
	"strings"
	"fmt"
)

// Cleans user provided text. Aggressively removes punctuation
func NormalizeInput(text string) string {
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

// NormalizePattern cleans AIML Pattern text. Only handles case and whitespace,
// does not strip punctuation (i.e. special pattern matching operators)
func NormalizePattern(text string) string {
	result := strings.ToUpper(strings.TrimSpace(text))

	for strings.Contains(result, "  ") {
		result = strings.ReplaceAll(result, "  ", " ")
	}

	return result
}

// Match Result holds pattern match info
type MatchResult struct {
	Matched bool
	Stars []string // Captured wildcard values
	Score int // Priority Score (match sorting)
}

func PatternMatch(b *Brain, pattern, input string) MatchResult {
	patternTokens := tokenizePattern(pattern)
	inputWords := strings.Fields(input)

	result := MatchResult{
		Matched: false,
		Stars: make([]string, 0),
		Score: 0,
	}

	// Per-Word Scoring Logic
	score := 0

	for _, token := range patternTokens {
		switch {
		case strings.HasPrefix(token, "$"):
			score += 100 // Highest Priority
		case token == "#":
			score += 80
		case token == "_":
			score += 60
		case strings.HasPrefix(token, "SET:"):
			score += 40
		case token == "^":
			score += 20
		case token == "*":
			score += 10 // Lowest priority
		default:
			score += 50 // Normal word priority
		}
	}
	result.Score = score
	
	matched, stars := matchWords(b, patternTokens, inputWords)
	if matched {
		result.Matched = true
		result.Stars = stars
	} else {
		result.Score = -1
	}

	return result
}

// matchWords recursively matches pattern words against input words
func matchWords (b *Brain, patternTokens, input []string) (bool, []string) {
	if len(patternTokens) == 0 {
		return len(input) == 0, []string{}
	}

	currentPattern := patternTokens[0]

	// Match Sets
	if strings.HasPrefix(currentPattern, "SET:") {
		if len(input) == 0 {
			return false, nil
		}
		setName := currentPattern[4:]
		if wordList, ok := b.sets[setName]; ok {
			// Per spec, try match 1 word, then 2, etc.
			for i := 1; i <= len(input); i++ {
				// Chunk of user input being tested
				inputChunk := strings.Join(input[:i], " ")

				// Check if chunk exists in set
				for _, setEntry := range wordList {
					if inputChunk == setEntry {
						// Match found! Match rest of pattern recursively
						if matched, remainingStars := matchWords(b, patternTokens[1:], input[i:]); matched {
							// Full match! Captured chunk should be in star
							return true, append([]string{inputChunk}, remainingStars...)
						}
					}
				}
			}
		}
		// No match found in set
		return false, nil
	}

	if currentPattern == "_" || currentPattern == "*" {
		// match ONE or MORE words
		if len(input) == 0 {
			return false, nil
		}
		for i := 1; i <= len(input); i++ {
			if matched, remainingStars := matchWords(b, patternTokens[1:], input[i:]); matched {
				captured := strings.Join(input[:i], " ")
				return true, append([]string{captured}, remainingStars...)
			}
		}
	} else if currentPattern == "^" || currentPattern == "#" {
		for i := 0; i <= len(input); i++ {
			if matched, remainingStars := matchWords(b, patternTokens[1:], input[i:]); matched {
				captured := strings.Join(input[:i], " ")
				return true, append([]string{captured}, remainingStars...)
			}
		}
	}

	// Exact Word Match
	wordToMatch := currentPattern
	if strings.HasPrefix(currentPattern, "$") {
		wordToMatch = currentPattern[1:]
	}
	if len(input) > 0 && wordToMatch == input[0] {
		return matchWords(b, patternTokens[1:], input[1:])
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

// tokenizePattern breaks a pattern string into an array of tokens,
// preserving wildcards and identifying <set> tags
func tokenizePattern(pattern string) []string {
	// Replace XML tags (ex. <set></set>) with a unique space-padded token.
	lowerPattern := strings.ToLower(pattern)
	temp := pattern
	for {
		start := strings.Index(lowerPattern, "<set>")
		if start == -1 {
			break
		}

		end := strings.Index(lowerPattern[start:], "</set>")
		if end == -1 {
			break
		}
		end += start

		// Extract setname from ORIGINAL pattern string to preserve case
		setName := temp[start+5 : end]
		setToken := fmt.Sprintf(" __SET:%s__ ", strings.TrimSpace(setName))
		temp = temp[:start] + setToken + temp[end+6:]
		lowerPattern = lowerPattern[:start] + setToken + lowerPattern[end+6:]
	}

	tokens := strings.Fields(temp)

	for i, token := range tokens {
		if strings.HasPrefix(token, "__SET:") && strings.HasSuffix(token, "__") {
			tokens[i] = strings.TrimPrefix(strings.TrimSuffix(token, "__"), "__")
		}
	}

	return tokens
}

