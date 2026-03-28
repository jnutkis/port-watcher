package detect

import (
	"path/filepath"
	"strings"
)

func DetectNode(processName, commandLine string) (bool, string) {
	name := strings.ToLower(processName)
	cmdTokens := tokenSet(commandLine)

	if name == "node" || name == "node.exe" {
		return true, "process-name"
	}

	if hasToken(cmdTokens, "node") || hasToken(cmdTokens, "node.exe") {
		return true, "command-line-node"
	}

	if hasToken(cmdTokens, "pnpm") || hasToken(cmdTokens, "npm") || hasToken(cmdTokens, "yarn") {
		return true, "node-tooling"
	}

	if hasToken(cmdTokens, "next") || hasToken(cmdTokens, "vite") || hasToken(cmdTokens, "tsx") || hasToken(cmdTokens, "nodemon") {
		return true, "js-dev-server"
	}

	return false, ""
}

func tokenSet(commandLine string) map[string]struct{} {
	tokens := make(map[string]struct{})
	for _, token := range splitCommandLine(commandLine) {
		cleaned := strings.Trim(token, `"'`)
		if cleaned == "" {
			continue
		}
		tokens[cleaned] = struct{}{}
		tokens[filepath.Base(cleaned)] = struct{}{}
	}
	return tokens
}

func splitCommandLine(commandLine string) []string {
	var tokens []string
	var current strings.Builder
	inQuotes := false

	for _, r := range strings.ToLower(commandLine) {
		switch r {
		case '"':
			inQuotes = !inQuotes
			current.WriteRune(r)
		case ' ', '\t', '\n', '\r':
			if inQuotes {
				current.WriteRune(r)
				continue
			}
			if current.Len() > 0 {
				tokens = append(tokens, current.String())
				current.Reset()
			}
		default:
			current.WriteRune(r)
		}
	}

	if current.Len() > 0 {
		tokens = append(tokens, current.String())
	}

	return tokens
}

func hasToken(tokens map[string]struct{}, token string) bool {
	_, ok := tokens[token]
	return ok
}
