package main

import (
	"bufio"
	"path/filepath"
	"fmt"
	"io"
	"os"
	"strings"
	"encoding/xml"
)

const historySize = 35

type Brain struct {
	categories []Category
	predicates map[string]string // Store bot predicates (variables)
	botProperties map[string]string // Store bot specific properties
	maps map[string]map[string]string // mapName -> key -> value
	sets map[string][]string // setName -> []words
	requestHistory []string
	responseHistory []string
	currentTopic string
	lastResponse string // Store last bot response for <that> matching
}

type processCtx struct {
	Brain *Brain
	PatternStars []string
	ThatStars []string
	TopicStars []string
	Depth int
}

func NewBrain() *Brain {
	botProps := make(map[string]string)
	botProps["name"] = "HAL"
	botProps["master"] = "JoeyHops"
	botProps["version"] = "0.0.1-alpha"
	botProps["location"] = "UrMoms"
	botProps["nullstar"] = "unknown"

	return &Brain{
		categories: make([]Category, 0),
		predicates: make(map[string]string),
		botProperties: botProps,
		maps: make(map[string]map[string]string),
		sets: make(map[string][]string),
		requestHistory: make([]string, 0, historySize),
		responseHistory: make([]string, 0, historySize),
		currentTopic: "*",
		lastResponse: "",
	}
}

func (b *Brain) LoadMap(filename string) error {
	file, err := os.Open(filename)
	if err != nil {
		return fmt.Errorf("failed to open map file '%s': %w", filename, err)
	}
	defer file.Close()

	mapName := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
	mapName = strings.ToUpper(mapName)

	if _, ok := b.maps[mapName]; !ok {
		b.maps[mapName] = make(map[string]string)
	}

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		parts := strings.SplitN(line, ":", 2)
		if len(parts) == 2 {
			key := strings.ToUpper(strings.TrimSpace(parts[0]))
			value := strings.TrimSpace(parts[1])
			if key != "" {
				b.maps[mapName][key] = value
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("error reading map file '%s': %w", filename, err)
	}

	fmt.Printf("Loaded map '%s' with %d entries.\n", mapName, len(b.maps[mapName]))
	return nil
}

func (b *Brain) LoadSet(filename string) error {
	file, err := os.Open(filename)
	if err != nil {
		return fmt.Errorf("failed to open set file: '%s': %w", filename, err)
	}
	defer file.Close()

	setName := strings.ToUpper(strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename)))

	if _, ok := b.sets[setName]; !ok {
		b.sets[setName] = []string{}
	}

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		word := strings.TrimSpace(scanner.Text())
		if word != "" {
			b.sets[setName] = append(b.sets[setName], strings.ToUpper(word))
		}
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("error reading set file '%s': %w", filename, err)
	}

	fmt.Printf("Loaded set '%s' with %d entires.\n", setName, len(b.sets[setName]))
	return nil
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
		topicName := NormalizePattern(topic.Name)
		for _, cat := range topic.Categories {
			cat.Topic = topicName
			b.categories = append(b.categories, cat)
		}
	}

	return nil
}

func (b *Brain) Respond(input string) string {
	response := b.respondWithDepth(input, 0)

	cleanResponse := NormalizeInput(response)
	cleanInput := NormalizeInput(input)

	// Record Chat History
	// Prepend new input to request history
	b.requestHistory = append([]string{cleanInput}, b.requestHistory...)
	// History too long?
	if len(b.requestHistory) > historySize {
		b.requestHistory = b.requestHistory[:historySize]
	}

	b.responseHistory = append([]string{cleanResponse}, b.responseHistory...)
	if len(b.responseHistory) > historySize {
		b.responseHistory = b.responseHistory[:historySize]
	}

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

	normalized := NormalizeInput(input)
	normalizedThat := NormalizeInput(b.lastResponse)
	normalizedTopic := NormalizeInput(b.currentTopic)	

	var bestMatch *Category
	var bestResult MatchResult
	var bestThatStars []string
	var bestTopicStars []string

	bestScore := -1

	for i := range b.categories {
		cat := &b.categories[i]

		normalizedPattern := NormalizePattern(cat.Pattern.Content)
		normalizedCatThat := NormalizePattern(cat.That.Content)
		normalizedCatTopic := NormalizePattern(cat.Topic)

		// Topic must match first
		topicResult := PatternMatch(b, normalizedCatTopic, normalizedTopic)
		if !topicResult.Matched {
			continue
		}

		patternResult := PatternMatch(b, normalizedPattern, normalized)
		if !patternResult.Matched {
			continue
		}

		currentScore := patternResult.Score

		// Topic match is more specific than wildcard topic
		if normalizedCatTopic != "*" {
			currentScore += 10000
		}

		var currentThatStars []string
		// check if <that> matches (if present in category)
		if cat.That.Content != "" {
			thatResult := PatternMatch(b, normalizedCatThat, normalizedThat)

			if !thatResult.Matched {
				continue // This category doesn't match because <that> doesn't match
			}

			// <that> matching gives higher priority
			currentScore += 10000
			currentThatStars = thatResult.Stars
		}

		if currentScore > bestScore {
			bestScore = currentScore
			bestMatch = cat
			bestResult = patternResult
			bestThatStars = currentThatStars
			bestTopicStars = topicResult.Stars
		}
	}

	if bestMatch == nil {
		return "I do not understand."
	}

	ctx := &processCtx{
		Brain: b,
		PatternStars: bestResult.Stars,
		ThatStars: bestThatStars,
		TopicStars: bestTopicStars,
		Depth: depth,
	}

	// process template with captured wildcards
	return b.processTemplate(bestMatch.Template.Nodes, ctx)
}

// processTemplate processes template tags including <star/>, <srai>, <get>, <set>, and <condition>
func (b *Brain) processTemplate(nodes []AIMLNode, ctx *processCtx) string {
	var responseBuilder strings.Builder

	for _, node := range nodes {
		// Nodes process themselves :3
		responseBuilder.WriteString(node.Process(ctx))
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

