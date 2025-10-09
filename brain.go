package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"encoding/xml"
)

type Brain struct {
	categories []Category
	predicates map[string]string // Store bot predicates (variables)
	botProperties map[string]string // Store bot specific properties
	currentTopic string
	lastResponse string // Store last bot response for <that> matching
}


func NewBrain() *Brain {
	botProps := make(map[string]string)
	botProps["name"] = "HAL"
	botProps["master"] = "JoeyHops"
	botProps["version"] = "0.0.1-alpha"
	botProps["location"] = "UrMoms"

	return &Brain{
		categories: make([]Category, 0),
		predicates: make(map[string]string),
		botProperties: botProps,
		currentTopic: "*",
		lastResponse: "",
	}
}


func (b *Brain) LoadAIML(filename string) error {
	file, err := os.Open(filename)
	if err != nil {
		return fmt.Errorf("Failed to open file: %w", err)
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		return fmt.Errorf("Failed to read file: %w", err)
	}

	var aiml AIML
	err = xml.Unmarshal(data, &aiml)
	if err != nil {
		return fmt.Errorf("failed to parse XML: %w", err)
	}

	// Add top-level categories
	for _, cat := range aiml.TopLevelCategories {
		cat.Topic = "*"
		b.categories = append(b.categories, cat)
	}

	// Add topic-level categories
	for _, topic := range aiml.Topics {
		for _, cat := range topic.Categories {
			cat.Topic = Normalize(topic.Name)
			b.categories = append(b.categories, cat)
		}
	}

	return nil
}

func (b *Brain) Respond(input string) string {
	response := b.respondWithDepth(input, 0)

	// Strip XML from response (then store <that>)
	b.lastResponse = strings.TrimSpace(stripXMLTags(response))

	return response
}

// respondWithDepth handles recursive SRAI calls with depth limiting
func (b *Brain) respondWithDepth(input string, depth int) string {
	const maxDepth = 50
	if depth > maxDepth {
		return "Error: Max recursion depth exceeded"
	}

	normalized := Normalize(input)
	normalizedThat := Normalize(b.lastResponse)
	normalizedTopic := Normalize(b.currentTopic)	

	var bestMatch *Category
	var bestResult MatchResult
	bestScore := -1

	for i := range b.categories {
		cat := &b.categories[i]

		// Topic must match first
		catTopic := Normalize(cat.Topic)
		if catTopic != normalizedTopic && catTopic != "*" {
			continue
		}

		pattern := Normalize(cat.Pattern)
		patternResult := PatternMatch(pattern, normalized)
		if !patternResult.Matched {
			continue
		}

		currentScore := patternResult.Score

		// Topic match is more specific than wildcard topic
		if catTopic != "*" {
			currentScore += 10000
		}

		// check if <that> matches (if present in category)
		if cat.That != "" {
			thatPattern := Normalize(cat.That)
			thatResult := PatternMatch(thatPattern, normalizedThat)

			if !thatResult.Matched {
				continue // This category doesn't match because <that> doesn't match
			}

			// <that> matching gives higher priority
			currentScore += 10000
		}

		if currentScore > bestScore {
			bestScore = currentScore
			bestMatch = cat
			bestResult = patternResult
		}
	}

	if bestMatch == nil {
		return "I do not understand."
	}

	// process template with captured wildcards
	return b.processTemplate(bestMatch.Template.Nodes, bestResult.Stars, depth)
}

// processTemplate processes template tags including <star/>, <srai>, <get>, <set>, and <condition>
func (b *Brain) processTemplate(nodes []AIMLNode, stars []string, depth int) string {
	var responseBuilder strings.Builder

	for _, node := range nodes {
		// Nodes process themselves :3
		responseBuilder.WriteString(node.Process(b, stars))
	}

	return CleanWhitespace(responseBuilder.String())
}

func stripXMLTags(text string) string {
	result := text
	for {
		start := strings.Index(result, "<")
		if start == -1 {
			break
		}
		end := strings.Index(result[start:], ">")
		if end == -1 {
			break
		}
		result = result[:start] + result[start+end+1:]
	}
	return result
}

