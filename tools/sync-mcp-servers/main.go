package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	apiv0 "github.com/modelcontextprotocol/registry/pkg/api/v0"
	"github.com/modelcontextprotocol/registry/pkg/model"
)

func main() {
	outputPath := flag.String("output", "data/seed.json", "Output file path for generated ServerJSON array (default: data/seed.json)")
	trackingDir := flag.String("dir", "./mcp-servers", "Directory containing tracking files (package.json, requirements.txt, Dockerfile)")
	flag.Parse()

	servers, err := parseTrackingFiles(*trackingDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error parsing tracking files: %v\n", err)
		os.Exit(1)
	}

	if len(servers) == 0 {
		fmt.Println("No servers found in tracking files")
		return
	}

	// Write to output file as JSON array
	data, err := json.MarshalIndent(servers, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error marshaling servers to JSON: %v\n", err)
		os.Exit(1)
	}

	if err := os.WriteFile(*outputPath, data, 0644); err != nil {
		fmt.Fprintf(os.Stderr, "Error writing output file: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Generated %d servers to %s\n", len(servers), *outputPath)

	// Also print to stdout for inspection
	fmt.Println("\nGenerated servers:")
	fmt.Println(string(data))
}

func parseTrackingFiles(dir string) ([]*apiv0.ServerJSON, error) {
	var servers []*apiv0.ServerJSON

	// Parse requirements.txt (PyPI packages)
	requirementsPath := filepath.Join(dir, "requirements.txt")
	if _, err := os.Stat(requirementsPath); err == nil {
		pypiServers, err := parseRequirementsTxt(requirementsPath)
		if err != nil {
			return nil, fmt.Errorf("error parsing requirements.txt: %w", err)
		}
		servers = append(servers, pypiServers...)
	}

	// Parse package.json (npm packages)
	packageJSONPath := filepath.Join(dir, "package.json")
	if _, err := os.Stat(packageJSONPath); err == nil {
		npmServers, err := parsePackageJSON(packageJSONPath)
		if err != nil {
			return nil, fmt.Errorf("error parsing package.json: %w", err)
		}
		servers = append(servers, npmServers...)
	}

	// Parse Dockerfile (Docker images)
	dockerfilePath := filepath.Join(dir, "Dockerfile")
	if _, err := os.Stat(dockerfilePath); err == nil {
		dockerServers, err := parseDockerfile(dockerfilePath)
		if err != nil {
			return nil, fmt.Errorf("error parsing Dockerfile: %w", err)
		}
		servers = append(servers, dockerServers...)
	}

	return servers, nil
}

func parseRequirementsTxt(path string) ([]*apiv0.ServerJSON, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var servers []*apiv0.ServerJSON
	scanner := bufio.NewScanner(file)
	// regex: package-name==version (handles extras in brackets)
	pkgRegex := regexp.MustCompile(`^([a-zA-Z0-9\-_.]+)(?:\[[^\]]*\])?==([a-zA-Z0-9\-_.]+)`)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		// Skip empty lines and comments
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		matches := pkgRegex.FindStringSubmatch(line)
		if len(matches) < 3 {
			fmt.Fprintf(os.Stderr, "Warning: Could not parse line in requirements.txt: %s\n", line)
			continue
		}

		pkgName := matches[1]
		version := matches[2]

		server := createPyPIServer(pkgName, version)
		servers = append(servers, server)
	}

	return servers, scanner.Err()
}

func parsePackageJSON(path string) ([]*apiv0.ServerJSON, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var pkg struct {
		Dependencies map[string]string `json:"dependencies"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return nil, err
	}

	var servers []*apiv0.ServerJSON
	for pkgName, version := range pkg.Dependencies {
		// Remove ^ and ~ version specifiers
		cleanVersion := strings.TrimPrefix(strings.TrimPrefix(version, "^"), "~")
		server := createNpmServer(pkgName, cleanVersion)
		servers = append(servers, server)
	}

	return servers, nil
}

func parseDockerfile(path string) ([]*apiv0.ServerJSON, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var servers []*apiv0.ServerJSON
	scanner := bufio.NewScanner(file)
	// regex: FROM image:tag
	fromRegex := regexp.MustCompile(`^FROM\s+([a-zA-Z0-9\-._/:]+)`)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		// Skip empty lines and comments
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		matches := fromRegex.FindStringSubmatch(line)
		if len(matches) < 2 {
			continue
		}

		imageRef := matches[1]
		server := createDockerServer(imageRef)
		servers = append(servers, server)
	}

	return servers, scanner.Err()
}

func createPyPIServer(pkgName, version string) *apiv0.ServerJSON {
	// Convert package name to mcpName format: io.registry.pypi/package-name
	mcpName := fmt.Sprintf("io.registry.pypi/%s", strings.ToLower(strings.ReplaceAll(pkgName, "_", "-")))

	return &apiv0.ServerJSON{
		Schema:      "https://static.modelcontextprotocol.io/schemas/2025-12-11/server.schema.json",
		Name:        mcpName,
		Version:     version,
		Description: fmt.Sprintf("PyPI package: %s", pkgName),
		Packages: []model.Package{
			{
				RegistryType: "pypi",
				Identifier:   pkgName,
				Version:      version,
				RunTimeHint:  "uv",
				Transport: model.Transport{
					Type: "stdio",
				},
			},
		},
	}
}

func createNpmServer(pkgName, version string) *apiv0.ServerJSON {
	mcpName := fmt.Sprintf("io.registry.npm/%s", strings.ToLower(pkgName))

	return &apiv0.ServerJSON{
		Schema:      "https://static.modelcontextprotocol.io/schemas/2025-12-11/server.schema.json",
		Name:        mcpName,
		Version:     version,
		Description: fmt.Sprintf("npm package: %s", pkgName),
		Packages: []model.Package{
			{
				RegistryType: "npm",
				Identifier:   pkgName,
				Version:      version,
				RunTimeHint:  "npx",
				Transport: model.Transport{
					Type: "stdio",
				},
			},
		},
	}
}

func createDockerServer(imageRef string) *apiv0.ServerJSON {
	// Extract image name and tag
	parts := strings.Split(imageRef, ":")
	tag := "latest"
	if len(parts) > 1 {
		tag = parts[1]
	}

	// Create a sanitized server name from image reference
	sanitized := strings.NewReplacer(
		"/", "-",
		":", "-",
		".", "-",
	).Replace(imageRef)

	mcpName := fmt.Sprintf("io.registry.docker/%s", strings.ToLower(sanitized))

	return &apiv0.ServerJSON{
		Schema:      "https://static.modelcontextprotocol.io/schemas/2025-12-11/server.schema.json",
		Name:        mcpName,
		Version:     tag,
		Description: fmt.Sprintf("Docker image: %s", imageRef),
		Packages: []model.Package{
			{
				RegistryType: "oci",
				Identifier:   imageRef,
				RunTimeHint:  "docker",
				Transport: model.Transport{
					Type: "stdio",
				},
			},
		},
	}
}
