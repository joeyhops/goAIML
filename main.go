package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// collectFiles takes a path and an extension, returns a slice of all matching files
// If the path is a file, it's returned. If it's a directory it's walked recursively
func collectFiles(path, extension string) ([]string, error) {
	var files []string
	cleanPath := strings.TrimSpace(path)

	info, err := os.Stat(cleanPath)
	if err != nil {
		return nil, fmt.Errorf("could not stat path '%s': %w", cleanPath, err)
	}

	if !info.IsDir() {
		// single file
		if filepath.Ext(cleanPath) == extension {
			files = append(files, cleanPath)
		}
		return files, nil
	}

	// It's a directory get to walkin!
	walkErr := filepath.Walk(cleanPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if !info.IsDir() && filepath.Ext(path) == extension {
			files = append(files, path)
		}

		return nil
	})

	if walkErr != nil {
		return nil, fmt.Errorf("error walking directory '%s': %w", cleanPath, walkErr)
	}

	return files, nil
}

func main() {
	mindPaths := flag.String("mind", "", "Comma-seperated list of AIML files or directories to load")
	mapPaths := flag.String("maps", "", "Comma-seperated list of .map files or directories")
	setPaths := flag.String("sets", "", "Comma-seperated list of .set files or directories")
	flag.Parse()

	var allAimlFiles, allMapFiles, allSetFiles []string

	for _, path := range strings.Split(*mindPaths, ",") {
		if path == "" { continue }
		files, err := collectFiles(path, ".aiml")
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		allAimlFiles = append(allAimlFiles, files...)
	}

	for _, path := range strings.Split(*mapPaths, ",") {
		if path == "" { continue }
		files, err := collectFiles(path, ".map")
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		allMapFiles = append(allMapFiles, files...)
	}
	
	for _, path := range strings.Split(*setPaths, ",") {
		if path == "" { continue }
		files, err := collectFiles(path, ".set")
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		allSetFiles	= append(allSetFiles, files...)
	}

	// Validate that we've got something to load
	if len(allAimlFiles) == 0 {
		fmt.Println("Error: No AIML Files found. Please specify at least one .aiml file or directory using the -mind flag.")
		flag.Usage()
		os.Exit(1)
	}

	brain := NewBrain()

	for _, file := range allSetFiles {
		if err := brain.LoadSet(file); err != nil {
			fmt.Printf("Error: loading set file '%s': %v\n", file, err)
		}
	}

	for _, file := range allMapFiles {
		if err := brain.LoadMap(file); err != nil {
			fmt.Printf("Error: loading map file '%s': %v\n", file, err)
		}
	}
	
	for _, file := range allAimlFiles {
		if err := brain.LoadAIML(file); err != nil {
			fmt.Printf("Error: loading AIML file '%s': %v\n", file, err)
		}
	}

	fmt.Println("---------------------------------")
	fmt.Printf("Brain loaded with %d categories from %d files.\n", len(brain.categories), len(allAimlFiles))
	fmt.Println("AIML Interpreter ready. Type 'quit' to exit.")
	fmt.Println("---------------------------------")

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
