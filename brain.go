package main

import (
	"fmt"
	"io"
	"math/rand"
	"os"
	"strings"
	"time"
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
	rand.Seed(time.Now().UnixNano())

	return &Brain{
		categories: make([]Category, 0),
		predicates: make(map[string]string),
		botProperties: make(map[string]string),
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
	return b.processTemplate(bestMatch.Template.Content, bestResult.Stars, depth)
}

// processTemplate processes template tags including <star/>, <srai>, <get>, <set>, and <condition>
func (b *Brain) processTemplate(template string, stars []string, depth int) string {
	// Processing order is important -> gotta handle the heirarchy properly
	result := template

	// First: Thinking and state changes (logic)
	// result = b.processThink(result, stars, depth) // Not implemented
	result = b.processSetTags(result, stars)

	// Second: Structural changes: conditions, randoms
	result = b.processConditions(result, stars, depth)
	result = b.processRandom(result, stars, depth)

	// Third: Substitutions
	result = replaceStarTags(result, stars)
	result = b.processGetTags(result)

	// Lastly: Recursion
	result = b.processSRAI(result, stars, depth)

	return strings.TrimSpace(result)
}

// processes <set name="x">value</set> tags
func (b *Brain) processSetTags(template string, stars []string) string {
	result := template

	for {
		start := strings.Index(result, "<set name=\"")
		if start == -1 {
			break
		}

		nameStart := start + 11
		nameEnd := strings.Index(result[nameStart:], "\"")
		if nameEnd == -1 {
			break
		}
		nameEnd += nameStart

		name := result[nameStart:nameEnd]

		contentStart := strings.Index(result[nameEnd:], ">")
		if contentStart == -1 {
			break
		}
		contentStart += nameEnd + 1

		// find </set>
		end := strings.Index(result[contentStart:], "</set>")
		if end == -1 {
			break
		}
		end += contentStart

		value := result[contentStart:end]
		value = replaceStarTags(value, stars)
		value = strings.TrimSpace(value)

		// Special handling for "topic"
		if strings.ToLower(name) == "topic" {
			b.currentTopic = Normalize(value)
		}

		b.predicates[name] = value

		// Replace set tag set with value (echos)
		result = result[:start] + value + result[end+6:]
	}
	return result
}

func (b *Brain) processConditions(template string, stars []string, depth int) string {
	result := template

	for {
		start := strings.Index(result, "<condition")
		if start == -1 {
			break
		}

		end := strings.Index(result[start:], "</condition>")
		if end == -1 {
			break
		}
		end += start

		// Extract full condition block
		conditionBlock := result[start:end+12]
		conditionResult := b.evalCondition(conditionBlock, stars, depth)

		result = result[:start] + conditionResult + result[end+12:]
	}
	return result
}

func (b *Brain) evalCondition(conditionBlock string, stars []string, depth int) string {
	// check if condiiton is simple (<condition name="x" value="y">...</condition>)
	if strings.Contains(conditionBlock, "name=\"") && strings.Contains(conditionBlock, "value=\"") {
		return b.evalSimpleCondition(conditionBlock, stars, depth)
	}

	// If not, must be multi-li
	return b.evalListCondition(conditionBlock, stars, depth)
}

func (b *Brain) evalSimpleCondition(conditionBlock string, stars []string, depth int) string {
	nameStart := strings.Index(conditionBlock, "name=\"") + 6
	nameEnd := strings.Index(conditionBlock[nameStart:], "\"") + nameStart
	name := conditionBlock[nameStart:nameEnd]

	// extract val
	valStart := strings.Index(conditionBlock, "value=\"") + 7
	valEnd := strings.Index(conditionBlock[valStart:], "\"") + valStart
	val := conditionBlock[valStart: valEnd]

	// extract content
	contentStart := strings.Index(conditionBlock, ">") + 1
	contentEnd := strings.Index(conditionBlock, "</condition>")
	content := conditionBlock[contentStart:contentEnd]

	// Check if predicate matches
	actualVal := b.predicates[name]
	if actualVal == val {
		return b.processTemplate(content, stars, depth)
	}

	return ""
}

func (b *Brain) evalListCondition(conditionBlock string, stars []string, depth int) string {
	// extract attribute name if present (single predicate mode)
	var predicateName string
	if strings.Contains(conditionBlock, "name=\"") {
		nameStart := strings.Index(conditionBlock, "name=\"") + 6
		nameEnd := strings.Index(conditionBlock[nameStart:], "\"") + nameStart
		predicateName = conditionBlock[nameStart:nameEnd]
	}

	// Find all condition items (<li>)
	content := conditionBlock
	contentStart := strings.Index(content, ">") + 1
	contentEnd := strings.Index(content, "</condition>")
	lisContent := conditionBlock[contentStart:contentEnd]

	// Process each item
	pos := 0
	for {
		liStart := strings.Index(lisContent[pos:], "<li")
		if liStart == -1 {
			break
		}
		liStart += pos

		liEnd := strings.Index(lisContent[liStart:], "</li>")
		if liEnd == -1 {
			break
		}
		liEnd += liStart

		liBlock := lisContent[liStart : liEnd+5]

		// Check if current <li> has name and value attributes
		var liName, liVal string
		hasName := strings.Contains(liBlock, "name=\"")
		hasVal := strings.Contains(liBlock, "value=\"")

		if hasName {
			nStart := strings.Index(liBlock, "name=\"") + 6
			nEnd := strings.Index(liBlock[nStart:], "\"") + nStart
			liName = conditionBlock[nStart:nEnd]
		} else {
			liName = predicateName
		}

		if hasVal {
			vStart := strings.Index(liBlock, "value=\"") + 7
			vEnd := strings.Index(liBlock[vStart:], "\"") + vStart
			liVal = liBlock[vStart:vEnd]
		}

		// Extract list item content
		liContentStart := strings.Index(liBlock, ">") + 1
		liContentEnd := strings.Index(liBlock, "</li>")
		liContent := liBlock[liContentStart:liContentEnd]

		// check if current li matches
		if liName != "" && liVal != "" {
			actualValue := b.predicates[liName]
			if actualValue == liVal {
				return b.processTemplate(liContent, stars, depth)
			}
		} else {
			//default case (no conditions)
			return b.processTemplate(liContent, stars, depth)
		}

		pos = liEnd + 5
	}

	return ""
}

// processRandom finds and processes <random> tags
func (b *Brain) processRandom(template string, stars []string, depth int) string {
	result := template

	for {
		start := strings.Index(result, "<random>")
		if start == -1 {
			break
		}

		end := strings.Index(result[start:], "</random>")
		if end == -1 {
			break
		}
		end += start

		// Extract <random> block contents
		randomBlock := result[start+8:end]

		liItems := make([]string, 0)
		pos := 0
		for {
			liStart := strings.Index(randomBlock[pos:], "<li>")
			if liStart == -1 {
				break
			}
			liStart += pos

			liEnd := strings.Index(randomBlock[liStart:], "</li>")
			if liEnd == -1 {
				break
			}
			liEnd += liStart

			// Extract <li> content
			liContent := randomBlock[liStart+4:liEnd]
			liItems = append(liItems, liContent)

			pos = liEnd + 5
		}

		var chosen string
		if len(liItems) > 0 {
			chosen = liItems[rand.Intn(len(liItems))]
			// Process chosen item
			chosen = b.processTemplate(chosen, stars, depth)
		}

		result = result[:start] + chosen + result[end+9:]
	}

	return result
}

// replaces <star/> tags with captured wildcard values
func replaceStarTags(template string, stars []string) string {
	result := template

	// replace <star/> or <star /> with first captured wildcard
	if len(stars) > 0 {
		result = strings.ReplaceAll(result, "<star/>", stars[0])
		result = strings.ReplaceAll(result, "<star />", stars[0])
	}

	for i, star := range stars {
		idx := i + 1
		result = strings.ReplaceAll(result, fmt.Sprintf(`<star index="%d"/>`, idx), star)
		result = strings.ReplaceAll(result, fmt.Sprintf(`<star index="%d" />`, idx), star)
	}

	return result
}

func (b *Brain) processGetTags(template string) string {
	result := template

	for {
		start := strings.Index(result, "<get name=\"")
		if start == -1 {
			break
		}

		nameStart := start + 11
		nameEnd := strings.Index(result[nameStart:], "\"")
		if nameEnd == -1 {
			break
		}
		nameEnd += nameStart

		name := result[nameStart:nameEnd]

		tagEnd := strings.Index(result[nameEnd:], "/>")
		if tagEnd == -1 {
			break
		}
		tagEnd += nameEnd + 2

		value := b.predicates[name]
		if value == "" {
			value = "unknown"
		}

		result = result[:start] + value + result[tagEnd:]
	}
	return result
}

// processSRAI finds and processes <srai> tags recursively
func (b *Brain) processSRAI(template string, stars []string, depth int) string {
	result := template

	for {
		start := strings.Index(result, "<srai>")
		if start == -1 {
			break;
		}

		end := strings.Index(result[start:], "</srai>")
		if end == -1 {
			break;
		}
		end += start

		// Extract <srai> tag contents
		sraiContent := result[start+6 : end]

		// First replace any <star/> tags in SRAI content
		sraiContent = replaceStarTags(sraiContent, stars)

		// Recursively process through brain
		sraiResponse := b.respondWithDepth(sraiContent, depth+1)

		// Replace <srai>...</srai> with response
		result = result[:start] + sraiResponse + result[end+7:]
	}
	return result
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

