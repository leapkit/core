// Package env provides explicit loading of .env files without init() side effects.
package env

import (
	"bufio"
	"io"
	"os"
	"strings"
)

// Load reads one or more .env files and sets environment variables that are not
// already defined in the current process environment.
//
// If no paths are provided, Load defaults to ".env". Missing files are ignored
// so Load can safely be called at the start of main() in production environments
// where configuration comes from real environment variables.
//
// When multiple paths are provided, earlier files take precedence over later ones.
func Load(paths ...string) error {
	if len(paths) == 0 {
		paths = []string{".env"}
	}

	for _, p := range paths {
		if err := loadFile(p); err != nil {
			return err
		}
	}

	return nil
}

func loadFile(path string) error {
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer file.Close()

	vars, err := parse(file)
	if err != nil {
		return err
	}

	for key, value := range vars {
		if key == "" {
			continue
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		if err := os.Setenv(key, value); err != nil {
			return err
		}
	}

	return nil
}

func parse(r io.Reader) (map[string]string, error) {
	vars := make(map[string]string)
	scanner := bufio.NewScanner(r)

	var key, value string
	var isMultiLine bool

	for scanner.Scan() {
		line := scanner.Text()

		if !isMultiLine {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}

			key, value, isMultiLine = parseLine(trimmed)
			if key == "" {
				continue
			}
		} else {
			value, isMultiLine = continueMultiLine(value, line)
		}

		vars[key] = value
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return vars, nil
}

func parseLine(line string) (key, value string, isMultiLine bool) {
	line = strings.TrimPrefix(line, "export ")

	k, v, ok := strings.Cut(line, "=")
	if !ok {
		return "", "", false
	}

	key = strings.TrimSpace(k)
	value = strings.TrimSpace(v)
	if key == "" {
		return "", "", false
	}

	if strings.HasPrefix(value, `"`) {
		if len(value) >= 2 && strings.HasSuffix(value, `"`) {
			return key, value[1 : len(value)-1], false
		}
		return key, value[1:] + "\n", true
	}

	if len(value) >= 2 && strings.HasPrefix(value, "'") && strings.HasSuffix(value, "'") {
		return key, value[1 : len(value)-1], false
	}

	return key, value, false
}

func continueMultiLine(value, line string) (string, bool) {
	if strings.HasSuffix(line, `"`) {
		return value + line[:len(line)-1], false
	}

	return value + line + "\n", true
}
