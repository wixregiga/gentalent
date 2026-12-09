package command

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"gentalent/internal/ai/domain"
	"gentalent/internal/ai/port"
)

const caseInstruction = "Answer concisely for a group text message: who is more talented between first_name and second_name? " +
	"Work in three quick steps. " +
	"1. Make a crisp, punchy 1-2 sentence case for first_name (first_case, under 260 characters), a crisp 1-2 sentence case for second_name (second_case, under 260 characters), and a clear short verdict naming who is more talented and why (pick, under 180 characters). Keep the entire text tight and SMS-friendly, under 800 characters total. Write plain text only with no markdown links, citations, or URLs. " +
	"2. For each of the two public figures, find ONE high-resolution, young-adult prime/peak-era (strictly adult 18+) photo that is conventionally attractive to the opposite sex and displays them in their best light. Never choose a minor/child photo, private individual, watermarked stock image, low-resolution thumbnail, or collage. Download them into raw_dir as first.jpg and second.jpg (or .png/.webp) and verify each saved file before answering. If a good photo cannot be downloaded for one or both, leave that filename empty rather than inventing one. " +
	"3. Return ONLY JSON matching the output schema. No second opinions. Do not inspect folders outside raw_dir."

type CaseMaker struct {
	providers []domain.Provider
	agents    map[string]port.CaseAgent
	images    port.ImageTool
}

func NewCaseMaker(providers []domain.Provider, agents map[string]port.CaseAgent, images port.ImageTool) (*CaseMaker, error) {
	if len(providers) == 0 {
		return nil, errors.New("no AI providers configured")
	}
	for _, provider := range providers {
		if agents[provider.CLI] == nil {
			return nil, fmt.Errorf("unsupported CLI provider: %s", provider.CLI)
		}
	}
	if images == nil {
		return nil, errors.New("no image tool configured")
	}
	return &CaseMaker{providers: providers, agents: agents, images: images}, nil
}

func (m *CaseMaker) MakeCase(ctx context.Context, subject domain.CaseSubject) (domain.CaseResult, error) {
	if ctx.Err() != nil {
		return domain.CaseResult{}, fmt.Errorf("case creation interrupted: %w", ctx.Err())
	}
	if strings.TrimSpace(subject.FirstName) == "" || strings.TrimSpace(subject.SecondName) == "" {
		return domain.CaseResult{}, errors.New("making a case needs two names")
	}
	if strings.TrimSpace(subject.Dir) == "" {
		return domain.CaseResult{}, errors.New("making a case needs an output folder")
	}
	prompt, err := casePrompt(subject)
	if err != nil {
		return domain.CaseResult{}, err
	}
	var failures []string
	for _, provider := range m.providers {
		if ctx.Err() != nil {
			return domain.CaseResult{}, fmt.Errorf("case creation interrupted: %w", ctx.Err())
		}
		answer, err := m.agents[provider.CLI].MakeCase(ctx, port.Task{
			Model:  provider.Model,
			Prompt: prompt,
			Folder: subject.Dir,
			Raw:    subject.Raw(),
		})
		if err != nil {
			if ctx.Err() != nil {
				return domain.CaseResult{}, fmt.Errorf("case creation interrupted: %w", ctx.Err())
			}
			failures = append(failures, fmt.Sprintf("%s (%s): %v", provider.CLI, provider.Model, err))
			continue
		}
		firstPhoto, err := m.preparePhoto(ctx, subject.Raw(), answer.FirstPhotoFile, subject.FirstPhotoPath(), subject.FirstFallbackPhoto)
		if err != nil {
			return domain.CaseResult{}, err
		}
		secondPhoto, err := m.preparePhoto(ctx, subject.Raw(), answer.SecondPhotoFile, subject.SecondPhotoPath(), subject.SecondFallbackPhoto)
		if err != nil {
			return domain.CaseResult{}, err
		}
		return domain.CaseResult{
			FirstCase:   answer.FirstCase,
			SecondCase:  answer.SecondCase,
			Pick:        answer.Pick,
			FirstPhoto:  firstPhoto,
			SecondPhoto: secondPhoto,
			Provider:    provider.Label(),
		}, nil
	}
	return domain.CaseResult{}, errors.New("all configured subscription AI providers failed: " + strings.Join(failures, " | "))
}

func (m *CaseMaker) preparePhoto(ctx context.Context, rawDir, photoFile, destination, fallback string) (string, error) {
	if photoFile != "" {
		raw := filepath.Join(rawDir, photoFile)
		if err := m.images.Check(ctx, raw); err == nil {
			if err := m.images.Optimize(ctx, raw, destination); err == nil {
				return destination, nil
			}
		}
		if ctx.Err() != nil {
			return "", fmt.Errorf("case creation interrupted: %w", ctx.Err())
		}
	}
	return strings.TrimSpace(fallback), nil
}

type caseRequest struct {
	Question    string `json:"question"`
	Instruction string `json:"instruction"`
	FirstName   string `json:"first_name"`
	SecondName  string `json:"second_name"`
	Context     string `json:"context,omitempty"`
	RawDir      string `json:"raw_dir"`
}

func casePrompt(subject domain.CaseSubject) (string, error) {
	first := strings.TrimSpace(subject.FirstName)
	second := strings.TrimSpace(subject.SecondName)
	encoded, err := json.Marshal(caseRequest{
		Question:    fmt.Sprintf("Who is more talented: %s vs %s?", first, second),
		Instruction: caseInstruction,
		FirstName:   first,
		SecondName:  second,
		Context:     strings.TrimSpace(subject.Context),
		RawDir:      subject.Raw(),
	})
	if err != nil {
		return "", fmt.Errorf("encoding the case prompt: %w", err)
	}
	return string(encoded), nil
}
