package main

import "encoding/xml"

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
	Content string `xml:",innerxml"`
}

