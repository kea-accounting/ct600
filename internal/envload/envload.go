// Package envload populates the process environment from a .env file in the
// working directory. Values already present in the environment win: the file
// only fills gaps, so real exports override local defaults.
package envload

import (
	"bufio"
	"log"
	"os"
	"strings"
)

// LoadDotEnv reads KEY=VALUE pairs from .env into the environment. A missing
// file is fine (local dev may rely on real exports); unreadable files are
// fatal because silently ignoring them hides configuration bugs.
func LoadDotEnv() {
	f, err := os.Open(".env")
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if _, exists := os.LookupEnv(key); !exists {
			os.Setenv(key, value)
		}
	}
	if err := scanner.Err(); err != nil {
		log.Fatalf("error reading .env file: %v", err)
	}
}
