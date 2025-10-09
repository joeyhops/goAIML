package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: go run . <path_to_aiml_file> [map_file]")
		os.Exit(1)
	}
	aimlFile := os.Args[1]
	mapFile := os.Args[2]

	brain := NewBrain()

	if err := brain.LoadMap(mapFile); err != nil {
		fmt.Printf("Error loading map file '%s': %v.\n", mapFile, err)
		return
	}

	err := brain.LoadAIML(aimlFile)
	if err != nil {
		fmt.Printf("Error loading AIML file '%s': %v\n", aimlFile, err)
		return
	}

	fmt.Printf("Loaded %d categories from %s.\n", len(brain.categories), aimlFile)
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

		if input != "" {
			response := brain.Respond(input)
			fmt.Println(response)
		}
	}

	if err := scanner.Err(); err != nil {
		fmt.Printf("Error reading input: %v\n", err)
	}
}
