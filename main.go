package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

func main() {
	brain := NewBrain()

	err := brain.LoadAIML("test_bot_props.aiml")
	if err != nil {
		fmt.Printf("Error loading AIML: %v\n", err)

		fmt.Println("Creating a dummy 'example.aiml'. Please populate it.")
		os.WriteFile("example.aiml", []byte("<aiml version=\"2.0\"></aiml>"), 0644)
		return
	}

	fmt.Printf("Loaded %d categories.\n", len(brain.categories))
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
