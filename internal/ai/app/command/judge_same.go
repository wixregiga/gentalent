package command

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gentalent/internal/ai/domain"
	"gentalent/internal/ai/port"
)

type SameJudge struct {
	providers []domain.Provider
	agents    map[string]port.SameAgent
}

func NewSameJudge(providers []domain.Provider, agents map[string]port.SameAgent) (*SameJudge, error) {
	if len(providers) == 0 {
		return nil, errors.New("no AI providers configured")
	}
	for _, provider := range providers {
		if agents[provider.CLI] == nil {
			return nil, fmt.Errorf("unsupported CLI provider: %s", provider.CLI)
		}
	}
	return &SameJudge{providers: providers, agents: agents}, nil
}

func (j *SameJudge) Judge(ctx context.Context, question domain.SameQuestion) (domain.SameVerdict, error) {
	if strings.TrimSpace(question.First.Name) == "" || strings.TrimSpace(question.Second.Name) == "" {
		return domain.SameVerdict{}, errors.New("a same check needs two names")
	}
	if question.Dir == "" {
		return domain.SameVerdict{}, errors.New("a same check needs a folder")
	}
	prompt, err := samePrompt(question)
	if err != nil {
		return domain.SameVerdict{}, err
	}
	var failures []string
	for _, provider := range j.providers {
		answer, err := j.agents[provider.CLI].JudgeSame(ctx, port.Task{
			Model:  provider.Model,
			Prompt: prompt,
			Folder: question.Dir,
			Raw:    question.Raw(),
		})
		if err == nil {
			return domain.SameVerdict{
				Same:     answer.Same,
				Reason:   answer.Reason,
				Provider: provider.Label(),
			}, nil
		}
		if ctx.Err() != nil {
			return domain.SameVerdict{}, fmt.Errorf("same check interrupted: %w", ctx.Err())
		}
		failures = append(failures, fmt.Sprintf("%s (%s): %v", provider.CLI, provider.Model, err))
	}
	return domain.SameVerdict{}, errors.New("all configured subscription AI providers failed: " + strings.Join(failures, " | "))
}

type sameRequest struct {
	Instruction string            `json:"instruction"`
	First       sameCandidateJSON `json:"first"`
	Second      sameCandidateJSON `json:"second"`
}

type sameCandidateJSON struct {
	Name      string   `json:"name"`
	Spellings []string `json:"spellings,omitempty"`
	Pitches   []string `json:"pitches,omitempty"`
}

const sameInstruction = "Judge whether these two entries refer to the same real-world person. " +
	"Account for misspellings, dropped or changed particles (such as de la vs de), missing accents, " +
	"nicknames, or well-known stage/birth names for one person. Set same to false if they are two " +
	"distinct real people with similar names. Give one concise sentence in reason (under 200 characters) " +
	"explaining why. Return ONLY JSON matching the output schema. Do not inspect folders outside raw_dir."

func samePrompt(question domain.SameQuestion) (string, error) {
	encoded, err := json.Marshal(sameRequest{
		Instruction: sameInstruction,
		First: sameCandidateJSON{
			Name:      strings.TrimSpace(question.First.Name),
			Spellings: question.First.Spellings,
			Pitches:   question.First.Pitches,
		},
		Second: sameCandidateJSON{
			Name:      strings.TrimSpace(question.Second.Name),
			Spellings: question.Second.Spellings,
			Pitches:   question.Second.Pitches,
		},
	})
	if err != nil {
		return "", fmt.Errorf("encoding the same check prompt: %w", err)
	}
	return string(encoded), nil
}
