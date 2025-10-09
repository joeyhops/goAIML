package main

import (
	"bufio"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"strings"
)

// Root AIML Document
type AIML struct {
	XMLName xml.Name `xml:"aiml"`
	Version string `xml:"version,attr"`
	Categories []Category `xml:"category"`
}

// Category represents a single AIML Category (pattern-template pair)
type Category struct {
	Pattern string `xml:"pattern"`
	That string `xml:"that,omitempty"`
	Template Template `xml:"template"`
}

type Template struct {
	Content string `xml:",innerxml"`
}

type Brain struct {
	categories []Category
	depth int // Track recursion depth (no infinite loops)
	predicates map[string]string // Store bot predicates (variables)
	lastResponse string // Store last bot response for <that> matching
}

func NewBrain() *Brain {
	return &Brain{
		categories: make([]Category, 0),
		depth: 0,
		predicates: make(map[string]string),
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

	b.categories = append(b.categories, aiml.Categories...)
	return nil
}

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

func (b *Brain) Respond(input string) string {
	response := b.respondWithDepth(input, 0)

	// Strip XML from response (then store <that>)
	b.lastResponse = stripXMLTags(response)

	return response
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

// respondWithDepth handles recursive SRAI calls with depth limiting
func (b *Brain) respondWithDepth(input string, depth int) string {
	const maxDepth = 50
	if depth > maxDepth {
		return "Error: Max recursion depth exceeded"
	}

	normalized := Normalize(input)
	normalizedThat := Normalize(b.lastResponse)

	var bestMatch *Category
	var bestResult MatchResult
	bestScore := -1

	for i := range b.categories {
		cat := &b.categories[i]
		pattern := Normalize(cat.Pattern)
		patternResult := PatternMatch(pattern, normalized)

		if !patternResult.Matched {
			continue
		}

		// check if <that> matches (if present in category)
		if cat.That != "" {
			thatPattern := Normalize(cat.That)
			thatResult := PatternMatch(thatPattern, normalizedThat)

			if !thatResult.Matched {
				continue // This category doesn't match because <that> doesn't match
			}

			// <that> matching gives higher priority
			patternResult.Score += 10000
		}

		if patternResult.Score > bestScore {
			bestScore = patternResult.Score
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
	result := template

	result = replaceStarTags(result, stars)
	result = b.processGetTags(result)
	result = b.processSetTags(result, stars)
	result = b.processConditions(result, stars, depth)
	result = b.processSRAI(result, stars, depth)

	return strings.TrimSpace(result)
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

func main() {
	brain := NewBrain()

	err := brain.LoadAIML("example.aiml")
	if err != nil {
		fmt.Printf("Error loading AIML: %v\n", err)
		return
	}

	fmt.Println("AIML Interpreter - Type 'quit' to exit")
	scanner := bufio.NewScanner(os.Stdin)
	
	for {
		fmt.Print("> ")
		
		if !scanner.Scan() {
			break
		}

		input := scanner.Text()

		if strings.ToLower(strings.TrimSpace(input)) == "quit" {
			break
		}

		response := brain.Respond(input)
		fmt.Println(response)
	}

	if err := scanner.Err(); err != nil {
		fmt.Printf("Error reading input: %v\n", err)
	}
}

