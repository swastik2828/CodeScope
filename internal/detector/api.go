package detector

import (
	"regexp"
	"strings"
)

type APIEndpoint struct {
	Method string `json:"method"`
	Route  string `json:"route"`
	File   string `json:"file"`
}

// APIDiscoverer scans source code lines for common routing patterns.
type APIDiscoverer struct {
	Endpoints []APIEndpoint
}

func NewAPIDiscoverer() *APIDiscoverer {
	return &APIDiscoverer{
		Endpoints: make([]APIEndpoint, 0),
	}
}

// ScanFile uses basic heuristics to find API routes (Example targeted at Go/Gin/Fiber).
func (a *APIDiscoverer) ScanFile(filePath, content string) {
	lines := strings.Split(content, "\n")
	
	// A naive regex to catch router definitions like: router.GET("/users", handler)
	// In production, this should be done via AST analysis for accuracy.
	routeRegex := regexp.MustCompile(`\.(GET|POST|PUT|PATCH|DELETE)\s*\(\s*["']([^"']+)["']`)

	for _, line := range lines {
		matches := routeRegex.FindStringSubmatch(line)
		if len(matches) == 3 {
			a.Endpoints = append(a.Endpoints, APIEndpoint{
				Method: strings.ToUpper(matches[1]),
				Route:  matches[2],
				File:   filePath,
			})
		}
	}
}