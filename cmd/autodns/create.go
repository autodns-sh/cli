package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
)

const createUsage = `autodns create <domain-name> [--api-url URL]

Create a DNS zone. When you can edit its AutoDNS parent, creating a child
switches its delegation immediately and moves the parent's records at and below
the child name into the new zone. An alias at the child name is replaced.
Uses the credentials saved by autodns login.
`

func runCreate(args []string) {
	if err := createCommand(context.Background(), args, os.Stdout, loadToken); err != nil {
		fatal("autodns: %v", err)
	}
}

func createCommand(ctx context.Context, args []string, out io.Writer, readToken func() (*savedToken, error)) error {
	name := ""
	base := envOrDefault("AUTODNS_API_URL", "https://app.autodns.sh")
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--help" || a == "-h":
			_, err := io.WriteString(out, createUsage)
			return err
		case a == "--api-url":
			if i+1 >= len(args) || args[i+1] == "" || strings.HasPrefix(args[i+1], "-") {
				return fmt.Errorf("--api-url requires a value")
			}
			i++
			base = args[i]
		case strings.HasPrefix(a, "--api-url="):
			base = strings.TrimPrefix(a, "--api-url=")
			if base == "" {
				return fmt.Errorf("--api-url requires a value")
			}
		case strings.HasPrefix(a, "-"):
			return fmt.Errorf("unknown flag %q", a)
		default:
			if name != "" {
				return fmt.Errorf("only one domain can be created at a time")
			}
			name = a
		}
	}
	if name == "" {
		return fmt.Errorf("missing domain argument (see autodns create --help)")
	}
	tok, err := readToken()
	if err != nil {
		return fmt.Errorf("not logged in: %w", err)
	}
	body, err := json.Marshal(map[string]string{"name": strings.TrimSuffix(name, ".")})
	if err != nil {
		return err
	}
	endpoint := strings.TrimRight(base, "/") + "/api/v1/domains"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := apiHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusCreated {
		return apiError(endpoint, resp, data)
	}
	var domain apiDomain
	if err = json.Unmarshal(data, &domain); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Created domain %s (%s)\n", domain.Name, domain.ID)
	return err
}
