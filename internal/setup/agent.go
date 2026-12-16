package setup

import (
	"errors"
	"strings"

	"github.com/HanzCEO/layzure/internal/assistant"
)

func (m *Manager) AgentConfig() (assistant.Config, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state.Step != 4 {
		return assistant.Config{}, errors.New("Finish mail setup before opening Agent.")
	}
	return m.state.Agent, nil
}

func (m *Manager) SaveAgentConfig(baseURL, model string, apiKey *string) (assistant.Config, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state.Step != 4 {
		return assistant.Config{}, errors.New("Finish mail setup before configuring Agent.")
	}
	config := assistant.Config{BaseURL: strings.TrimSpace(baseURL), Model: strings.TrimSpace(model)}
	if config.BaseURL != "" || config.Model != "" || (apiKey != nil && *apiKey != "") {
		if err := config.Validate(); err != nil {
			return assistant.Config{}, err
		}
		switch {
		case apiKey != nil:
			config.APIKey = *apiKey
		case config.BaseURL == m.state.Agent.BaseURL:
			config.APIKey = m.state.Agent.APIKey
		}
	}
	next := m.state
	next.Agent = config
	if err := m.save(next); err != nil {
		return assistant.Config{}, err
	}
	return config, nil
}
