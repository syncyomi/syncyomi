package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
)

type Capabilities struct {
	Features       []string
	SuggestedParts int
}

func (c Capabilities) HasFeature(name string) bool {
	return slices.Contains(c.Features, name)
}

func (s *SyncServer) Capabilities(ctx context.Context) (Capabilities, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.BaseURL+"/api/sync/v2/capabilities", nil)
	if err != nil {
		return Capabilities{}, err
	}
	req.Header.Set("X-API-Token", s.APIKey)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Capabilities{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Capabilities{}, fmt.Errorf("capabilities: status %d", resp.StatusCode)
	}
	var body struct {
		Features []string `json:"features"`
		FullSync struct {
			Parts int `json:"parts"`
		} `json:"fullSync"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return Capabilities{}, fmt.Errorf("capabilities: %w", err)
	}
	return Capabilities{Features: body.Features, SuggestedParts: body.FullSync.Parts}, nil
}
