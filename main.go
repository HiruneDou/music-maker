package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/joho/godotenv"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	// Look for .env in the working directory first, then next to the executable.
	// MCP clients often start the server from an unrelated working directory.
	var dirs []string
	if wd, err := os.Getwd(); err == nil {
		dirs = append(dirs, wd)
	}
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	loaded, err := loadEnvFiles(dirs...)
	if err != nil {
		log.Fatalf("failed to load .env: %v", err)
	}
	for _, path := range loaded {
		log.Printf("loaded environment from %s", path)
	}

	apiKey := os.Getenv("ELEVEN_LABS_API_KEY")
	if apiKey == "" {
		log.Fatal("ELEVEN_LABS_API_KEY is not set. Set it in the environment or in a .env file (see .env.example)")
	}

	client := newElevenLabsClient(apiKey, os.Getenv("ELEVEN_LABS_OUTPUT_DIR"))

	server := mcp.NewServer(&mcp.Implementation{
		Name:    "elevenlabs-audio",
		Version: "0.1.0",
	}, nil)

	mcp.AddTool(server, &mcp.Tool{
		Name: "generate_sound_effect",
		Description: "Generate a sound effect from a text description using ElevenLabs. " +
			"Write the text prompt in English for best results. Saves an audio file and returns its path.",
	}, client.generateSoundEffect)

	mcp.AddTool(server, &mcp.Tool{
		Name: "generate_music",
		Description: "Compose music using ElevenLabs. Provide either a text 'prompt' (English recommended) " +
			"or a detailed 'composition_plan' (JSON string). Saves an audio file and returns its path.",
	}, client.generateMusic)

	if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Fatal(err)
	}
}

// loadEnvFiles loads every .env found in dirs, in order. godotenv.Load never
// overrides variables that are already set, so earlier directories take
// precedence and later ones only fill in keys that are still missing.
func loadEnvFiles(dirs ...string) ([]string, error) {
	var loaded []string
	seen := make(map[string]bool)
	for _, dir := range dirs {
		path := filepath.Join(dir, ".env")
		if seen[path] {
			continue
		}
		seen[path] = true
		_, err := os.Stat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return loaded, fmt.Errorf("checking %s: %w", path, err)
		}
		if err := godotenv.Load(path); err != nil {
			return loaded, fmt.Errorf("loading %s: %w", path, err)
		}
		loaded = append(loaded, path)
	}
	return loaded, nil
}
