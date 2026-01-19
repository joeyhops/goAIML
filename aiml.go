package main

import (
	"encoding/xml"
	"fmt"
	"io"
	"strings"
	"math/rand"
)

// AIMLNode is the base interface that processed template nodes must satisfy
// The context holds dynamic data needed for processing, such as stars/wildcards
type AIMLNode interface {
	Process(ctx *processCtx) string
}

// TextNode represents plain text content in tempalte
type TextNode struct {
	Text string
}

func (n *TextNode) Process(ctx *processCtx) string {
	return n.Text
}

// ThinkNode represents a <think> tag. Processes child nodes but produces no output
type ThinkNode struct {
	Children []AIMLNode
}

func (n *ThinkNode) Process(ctx *processCtx) string {
	for _, child := range n.Children {
		child.Process(ctx)
	}
	// Return empty string
	return ""
}

// ThatStarNode represents <thatstar/> tag
type ThatStarNode struct {
	Index int
}

func (n *ThatStarNode) Process(ctx *processCtx) string {
	stars := ctx.ThatStars
	var starVal string
	if n.Index > 0 && n.Index <= len(stars) {
		starVal = stars[n.Index-1]
	} else if len(stars) > 0 {
		starVal = stars[0]
	}

	if starVal == "" {
		return ctx.Brain.botProperties["nullstar"]
	}
	return starVal
}

// TopicStarNode represents <topicstar/> tag
type TopicStarNode struct {
	Index int
}

func (n *TopicStarNode) Process(ctx *processCtx) string {
	stars := ctx.TopicStars
	var starVal string
	if n.Index > 0 && n.Index <= len(stars) {
		starVal = stars[n.Index-1]
	} else if len(stars) > 0 {
		starVal = stars[0]
	}

	if starVal == "" {
		return ctx.Brain.botProperties["nullstar"]
	}
	return starVal
}

// StarNode represents a <star /> tag
type StarNode struct {
	Index int // 1-based index
}

func (n *StarNode) Process(ctx *processCtx) string {
	stars := ctx.PatternStars
	var starVal string
	if n.Index > 0 && n.Index <= len(stars) {
		starVal = stars[n.Index-1]
	} else if len(stars) > 0 {
		starVal = stars[0]
	}

	if starVal == "" {
		return ctx.Brain.botProperties["nullstar"]
	}
	return starVal
}

// SraiNode represents <srai> tag. Contains child nodes
type SraiNode struct {
	Children []AIMLNode
}

func (n *SraiNode) Process(ctx *processCtx) string {
	// Process children to resolve content of srai tag
	var sraiContentBuilder strings.Builder
	for _, child := range n.Children {
		sraiContentBuilder.WriteString(child.Process(ctx))
	}
	sraiContent := sraiContentBuilder.String()

	// Pass resolved content back to brain for new response
	// Use brains recursive responding method
	// NOTE: Placehold depth used
	return ctx.Brain.respondWithDepth(sraiContent, ctx.Depth+1)
}

type RequestNode struct {
	Index int // 1-based index
}

func (n *RequestNode) Process(ctx *processCtx) string {
	sliceIndex := n.Index - 1

	// check history bounds
	if sliceIndex >= 0 && sliceIndex < len(ctx.Brain.requestHistory) {
		return ctx.Brain.requestHistory[sliceIndex]
	}

	return "unknown"
}

type ResponseNode struct {
	Index int // 1-based index
}

func (n *ResponseNode) Process(ctx *processCtx) string {
	sliceIndex := n.Index - 1

	// check history bounds
	if sliceIndex >= 0 && sliceIndex < len(ctx.Brain.responseHistory) {
		return ctx.Brain.responseHistory[sliceIndex]
	}

	return "unknown"
}

type BotNode struct {
	Name string
}

func (n *BotNode) Process(ctx *processCtx) string {
	if val, ok := ctx.Brain.botProperties[n.Name]; ok {
		return val
	}
	return "unknown"
}

// GetNode represents <get name="..."/> tag
type GetNode struct {
	Name string
}

func (n *GetNode) Process(ctx *processCtx) string {
	if val, ok := ctx.Brain.predicates[n.Name]; ok {
		return val
	}
	return "unknown"
}

// SetNode represents <set name="...">...</set> tag
type SetNode struct {
	Name string
	Children []AIMLNode
}

func (n *SetNode) Process(ctx *processCtx) string {
	var valBuilder strings.Builder
	for _, child := range n.Children {
		valBuilder.WriteString(child.Process(ctx))
	}
	val := strings.TrimSpace(valBuilder.String())

	if strings.ToLower(n.Name) == "topic" {
		ctx.Brain.currentTopic = NormalizePattern(val)
	}
	ctx.Brain.predicates[n.Name] = val

	return val
}

type RandomNode struct {
	ListItems [][]AIMLNode
}

func (n *RandomNode) Process(ctx *processCtx) string {
	if len(n.ListItems) == 0 {
		return ""
	}

	randomIdx := rand.Intn(len(n.ListItems))
	chosenItem := n.ListItems[randomIdx]

	var resultBuilder strings.Builder
	for _, node := range chosenItem {
		resultBuilder.WriteString(node.Process(ctx))
	}

	return resultBuilder.String()
}

// Represents a single <li> item inside a block <condition>
type ConditionListItem struct {
	Value string
	Children []AIMLNode
}

type ConditionNode struct {
	Name string // Predicate name to check

	// For simple conditions: <condition name="x" value="y">...</condition>
	Value string
	Children []AIMLNode

	// For block conditions: <condition name="x"><li>...</li></condition>
	ListItems []ConditionListItem
}

func (n *ConditionNode) Process(ctx *processCtx) string {
	// Simple Condition Handling
	// Value is set in condition tag
	if n.Value != "" {
		predicateValue := ctx.Brain.predicates[n.Name]
		if predicateValue == n.Value {
			var resultBuilder strings.Builder
			for _, node := range n.Children {
				resultBuilder.WriteString(node.Process(ctx))
			}
			return resultBuilder.String()
		}
		return "" // No match
	}

	// Block Condition Handling
	predicateValue := ctx.Brain.predicates[n.Name]
	for _, item := range n.ListItems {
		// An <li> with no value is the default case (always matches)
		if item.Value == "" {
			var resultsBuilder strings.Builder
			for _, node := range item.Children {
				resultsBuilder.WriteString(node.Process(ctx))
			}
			return resultsBuilder.String()
		}

		// If the predicates value matches the <li>'s value, we process it here
		if predicateValue == item.Value {
			var resultsBuilder strings.Builder
			for _, node := range item.Children {
				resultsBuilder.WriteString(node.Process(ctx))
			}
			return resultsBuilder.String()
		}
	}
	return "" // No <li>'s matched'
}

// MapNode represents a <map name="...">...</map> tag for knowledge lookups
type MapNode struct {
	Name string
	Children []AIMLNode
}

func (n *MapNode) Process(ctx *processCtx) string {
	// 1. Process the children to resolve the key
	// Key might be <star/>, <get/>, or a regular pattern
	var keyBuilder strings.Builder
	for _, child := range n.Children {
		keyBuilder.WriteString(child.Process(ctx))
	}
	key := strings.TrimSpace(keyBuilder.String())

	// 2. Loop up key in the specified map
	mapName := strings.ToUpper(n.Name)
	if brainMap, ok := ctx.Brain.maps[mapName]; ok {
		if value, ok := brainMap[key]; ok {
			return value
		}
	}

	// 3. Return default value if not found
	return "unknown"
}

// Root AIML Document
// contains top-level categories and topics
type AIML struct {
	XMLName xml.Name `xml:"aiml"`
	Version string `xml:"version,attr"`
	TopLevelCategories []Category `xml:"category"`
	Topics []Topic `xml:"topic"`
}

// topics encapsulate categories
type Topic struct {
	Name string `xml:"name,attr"`
	Categories []Category `xml:"category"`
}

type Pattern struct {
	Content string `xml:",innerxml"`
}

type That struct {
	Content string `xml:",innerxml"`
}

// Category represents a single AIML Category (pattern-template pair)
type Category struct {
	Pattern Pattern `xml:"pattern"`
	That That `xml:"that,omitempty"`
	Template Template `xml:"template"`
	Topic string // Not an XML tag, set manually after parsing
}

type Template struct {
	Nodes []AIMLNode
}

func (t *Template) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	nodes, err := parseAIMLNodes(d, start.Name.Local)
	if err != nil {
		return err
	}
	t.Nodes = nodes
	return nil
}

func parseAIMLNodes(d *xml.Decoder, stopTag string) ([]AIMLNode, error) {
	nodes := []AIMLNode{}
	for {
		token, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}

		switch tok := token.(type) {
		case xml.StartElement:
			// create appropriate node for each element start tag
			// If the node is a container, recursively calls back into here
			var node AIMLNode
			var parseErr error

			// Create node type based on tag name
			switch tok.Name.Local {
			case "star":
				index := 1 // default for <star/>
				for _, attr := range tok.Attr {
					if attr.Name.Local == "index" {
						fmt.Sscanf(attr.Value, "%d", &index)
					}
				}
				node = &StarNode{Index: index}
				// <star/> is self-closing, consume EndElement token immediate
				d.Token()
			case "thatstar":
				index := 1
				for _, attr := range tok.Attr {
					if attr.Name.Local == "index" {
						fmt.Sscanf(attr.Value, "%d", &index)
					}
				}
				node = &ThatStarNode{Index: index}
				d.Token()
			case "topicstar":
				index := 1
				for _, attr := range tok.Attr {
					if attr.Name.Local == "index" {
						fmt.Sscanf(attr.Value, "%d", &index)
					}
				}
				node = &TopicStarNode{Index: index}
				d.Token()
			case "srai":
				children, pErr := parseAIMLNodes(d, "srai")
				node, parseErr = &SraiNode{Children: children}, pErr
			case "get":
				var name string
				for _, attr := range tok.Attr {
					if attr.Name.Local == "name" {
						name = attr.Value
					}
				}
				node = &GetNode{Name: name}
				d.Token() // consume EndElement
			case "set":
				var name string
				for _, attr := range tok.Attr {
					if attr.Name.Local == "name" {
						name = attr.Value
					}
				}
				children, pErr := parseAIMLNodes(d, "set")
				node, parseErr = &SetNode{Name: name, Children: children}, pErr
			case "random":
				node, parseErr = parseRandom(d, tok)
			case "condition":
				node, parseErr = parseCondition(d, tok)
			case "map":
				var name string
				for _, attr := range tok.Attr {
					if attr.Name.Local == "name" {
						name = attr.Value
					}
				}
				children, pErr := parseAIMLNodes(d, "map")
				node, parseErr = &MapNode{Name: name, Children: children}, pErr
			case "think":
				children, pErr := parseAIMLNodes(d, "think")
				node, parseErr = &ThinkNode{Children: children}, pErr
			case "request":
				index := 1
				for _, attr := range tok.Attr {
					if attr.Name.Local == "index" {
						fmt.Sscanf(attr.Value, "%d", &index)
					}
				}
				node = &RequestNode{Index: index}
				d.Token()
			case "response":
				index := 1
				for _, attr := range tok.Attr {
					if attr.Name.Local == "index" {
						fmt.Sscanf(attr.Value, "%d", &index)
					}
				}
				node = &ResponseNode{Index: index}
				d.Token()
			case "bot":
				var name string
				for _, attr := range tok.Attr {
					if attr.Name.Local == "name" {
						name = attr.Value
					}
				}
				node = &BotNode{Name: name}
				d.Token() // Consume EndElement, <bot /> is self-closing 
			default:
				node = &TextNode{Text: fmt.Sprintf("<%s>", tok.Name.Local)}
				d.Token() // Consume EndElement
			}

			if parseErr != nil {
				return nil, parseErr
			}
			nodes = append(nodes, node)

		case xml.CharData:
			text := string(tok)
			// Keep tree clean by trimming out whitespace only nodes
			if strings.TrimSpace(text) != "" {
				nodes = append(nodes, &TextNode{Text: text})
			}

		case xml.EndElement:
			// If we've reached the end of our template tag then we're done
			if tok.Name.Local == stopTag {
				return nodes, nil
			}
		}
	}
	return nodes, nil
}

func parseRandom(d *xml.Decoder, start xml.StartElement) (*RandomNode, error) {
	node := &RandomNode{ListItems: [][]AIMLNode{}}
	for {
		token, err := d.Token()
		if err == io.EOF { break }
		if err != nil { return nil, err }

		switch tok := token.(type) {
		case xml.StartElement:
			if tok.Name.Local == "li" {
				children, err := parseAIMLNodes(d, "li")
				if err != nil {
					return nil, err
				}
				node.ListItems = append(node.ListItems, children)
			}
		case xml.EndElement:
			if tok.Name.Local == start.Name.Local {
				return node, nil
			}
		}
	}
	return node, nil
}

func parseCondition(d *xml.Decoder, start xml.StartElement) (*ConditionNode, error) {
	node := &ConditionNode{}
	hasSimpleValue := false

	// read attrs on <condition> tag directly
	for _, attr := range start.Attr {
		if attr.Name.Local == "name" {
			node.Name = attr.Value
		}
		if attr.Name.Local == "value" {
			node.Value = attr.Value
			hasSimpleValue = true
		}
	}

	// If it's simple, we only need to parse it's children before returning
	if hasSimpleValue {
		children, err := parseAIMLNodes(d, "condition")
		if err != nil {
			return nil, err
		}
		node.Children = children
		return node, nil
	}

	// Block conditions (parse <li> items)
	for {
		token, err := d.Token()
		if err == io.EOF { break }
		if err != nil { return nil, err }

		switch tok := token.(type) {
		case xml.StartElement:
			if tok.Name.Local == "li" {
				listItem := ConditionListItem{}

				// AIML2.0 prefers value as attr on <li> ??
				for _, attr := range tok.Attr {
					if attr.Name.Local == "value" {
						listItem.Value = attr.Value
					}
				}

				children, err := parseAIMLNodes(d, "li")
				if err != nil {
					return nil, err
				}
				listItem.Children = children
				node.ListItems = append(node.ListItems, listItem)
			}
		case xml.EndElement:
			if tok.Name.Local == start.Name.Local {
				return node, nil
			}
		}
	}
	return node, nil
}

