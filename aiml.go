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
	Process(b *Brain, stars []string) string
}

// TextNode represents plain text content in tempalte
type TextNode struct {
	Text string
}

func (n *TextNode) Process(b *Brain, stars []string) string {
	return n.Text
}

// StarNode represents a <star /> tag
type StarNode struct {
	Index int // 1-based index
}

func (n *StarNode) Process(b *Brain, stars []string) string {
	if n.Index > 0 && n.Index <= len(stars) {
		return stars[n.Index-1]
	}
	// Default to first star if index is invalid or 0 (i.e. bare <star/>)
	if len(stars) > 0 {
		return stars[0]
	}
	return ""
}

// SraiNode represents <srai> tag. Contains child nodes
type SraiNode struct {
	Children []AIMLNode
}

func (n *SraiNode) Process(b *Brain, stars []string) string {
	// Process children to resolve content of srai tag
	var sraiContentBuilder strings.Builder
	for _, child := range n.Children {
		sraiContentBuilder.WriteString(child.Process(b, stars))
	}
	sraiContent := sraiContentBuilder.String()

	// Pass resolved content back to brain for new response
	// Use brains recursive responding method
	// NOTE: Placehold depth used
	return b.respondWithDepth(sraiContent, 1)
}

// GetNode represents <get name="..."/> tag
type GetNode struct {
	Name string
}

func (n *GetNode) Process(b *Brain, stars []string) string {
	if val, ok := b.predicates[n.Name]; ok {
		return val
	}
	return "unknown"
}

// SetNode represents <set name="...">...</set> tag
type SetNode struct {
	Name string
	Children []AIMLNode
}

func (n *SetNode) Process(b *Brain, stars []string) string {
	var valBuilder strings.Builder
	for _, child := range n.Children {
		valBuilder.WriteString(child.Process(b, stars))
	}
	val := strings.TrimSpace(valBuilder.String())

	if strings.ToLower(n.Name) == "topic" {
		b.currentTopic = Normalize(val)
	}
	b.predicates[n.Name] = val

	return val
}

type RandomNode struct {
	ListItems [][]AIMLNode
}

func (n *RandomNode) Process(b *Brain, stars []string) string {
	if len(n.ListItems) == 0 {
		return ""
	}

	randomIdx := rand.Intn(len(n.ListItems))
	chosenItem := n.ListItems[randomIdx]

	var resultBuilder strings.Builder
	for _, node := range chosenItem {
		resultBuilder.WriteString(node.Process(b, stars))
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

func (n *ConditionNode) Process(b *Brain, stars []string) string {
	// Simple Condition Handling
	// Value is set in condition tag
	if n.Value != "" {
		predicateValue := b.predicates[n.Name]
		if predicateValue == n.Value {
			var resultBuilder strings.Builder
			for _, node := range n.Children {
				resultBuilder.WriteString(node.Process(b, stars))
			}
			return resultBuilder.String()
		}
		return "" // No match
	}

	// Block Condition Handling
	predicateValue := b.predicates[n.Name]
	for _, item := range n.ListItems {
		// An <li> with no value is the default case (always matches)
		if item.Value == "" {
			var resultsBuilder strings.Builder
			for _, node := range item.Children {
				resultsBuilder.WriteString(node.Process(b, stars))
			}
			return resultsBuilder.String()
		}

		// If the predicates value matches the <li>'s value, we process it here
		if predicateValue == item.Value {
			var resultsBuilder strings.Builder
			for _, node := range item.Children {
				resultsBuilder.WriteString(node.Process(b, stars))
			}
			return resultsBuilder.String()
		}
	}
	return "" // No <li>'s matched'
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

// Category represents a single AIML Category (pattern-template pair)
type Category struct {
	Pattern string `xml:"pattern"`
	That string `xml:"that,omitempty"`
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

// parseChildren is a recursive helper for parsing nodes inside a container tag
func parseChildren(d *xml.Decoder, start xml.StartElement) ([]AIMLNode, error) {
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
			// Recursively parse children for container tags
			children, err := parseChildren(d, tok)
			if err != nil {
				return nil, err
			}

			// Create node type based on tag name
			switch tok.Name.Local {
			case "star":
				index := 1 // default for <star/>
				for _, attr := range tok.Attr {
					if attr.Name.Local == "index" {
						fmt.Sscanf(attr.Value, "%d", &index)
					}
				}
				nodes = append(nodes, &StarNode{Index: index})
			case "srai":
				nodes = append(nodes, &SraiNode{Children: children})
			case "get":
				var name string
				for _, attr := range tok.Attr {
					if attr.Name.Local == "name" {
						name = attr.Value
					}
				}
				nodes = append(nodes, &GetNode{Name: name})
			case "set":
				var name string
				for _, attr := range tok.Attr {
					if attr.Name.Local == "name" {
						name = attr.Value
					}
				}
				nodes = append(nodes, &SetNode{Name: name, Children: children})
			default:
				nodes = append(nodes, &TextNode{Text: fmt.Sprintf("<%s>", tok.Name.Local)})
			}

		case xml.CharData:
			text := string(tok)
			if strings.TrimSpace(text) != "" {
				nodes = append(nodes, &TextNode{Text: text})
			}

		case xml.EndElement:
			// If we've reached the end of our template tag then we're done
			if (tok.Name.Local == start.Name.Local) {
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

