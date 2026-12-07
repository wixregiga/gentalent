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

const (
	championStagedFile      = "optimized.jpg"
	fallbackProviderLabel   = "fallback"
	crownedPhotoLabel       = "crowned_photo"
	championPortraitSummary = "Work in three quick steps. 1. Find ONE high-resolution, conventionally attractive, iconic prime/heyday portrait photo of the named public figure. " +
		"Never choose a private individual, watermarked stock image, low-resolution thumbnail, or collage. If no clear portrait of this public figure can be found, set found to false, leave the other fields empty and stop. " +
		"2. Download that single portrait into raw_dir as champion.jpg (or .png/.webp) and verify the file is saved before you answer. " +
		"3. Answer with photo_file set to the saved filename, source_url set to the page or image source URL (or empty), and summary set to a short one-line description of the portrait. " +
		"No second opinions. Return ONLY JSON matching the output schema. Do not inspect folders outside raw_dir."
)

type ChampionPortraitCreator struct {
	providers []domain.Provider
	agents    map[string]port.ChampionPortraitAgent
	images    port.ImageTool
	crown     port.CrownDecorator
}

func NewChampionPortraitCreator(
	providers []domain.Provider,
	agents map[string]port.ChampionPortraitAgent,
	images port.ImageTool,
	crown port.CrownDecorator,
) (*ChampionPortraitCreator, error) {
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
	if crown == nil {
		return nil, errors.New("no crown decorator configured")
	}
	return &ChampionPortraitCreator{
		providers: providers,
		agents:    agents,
		images:    images,
		crown:     crown,
	}, nil
}

func (c *ChampionPortraitCreator) Create(ctx context.Context, subject domain.ChampionSubject) (domain.ChampionMediaResult, error) {
	if ctx.Err() != nil {
		return domain.ChampionMediaResult{}, fmt.Errorf("champion media interrupted: %w", ctx.Err())
	}
	if strings.TrimSpace(subject.Name) == "" {
		return domain.ChampionMediaResult{}, errors.New("champion media needs a champion name")
	}
	if strings.TrimSpace(subject.Dir) == "" {
		return domain.ChampionMediaResult{}, errors.New("champion media needs an output folder")
	}
	prompt, err := championPortraitPrompt(subject)
	if err != nil {
		return domain.ChampionMediaResult{}, err
	}

	var failures []string
	for _, provider := range c.providers {
		if ctx.Err() != nil {
			return domain.ChampionMediaResult{}, fmt.Errorf("champion media interrupted: %w", ctx.Err())
		}
		answer, err := c.agents[provider.CLI].FindPortrait(ctx, port.Task{
			Model:  provider.Model,
			Prompt: prompt,
			Folder: subject.Dir,
			Raw:    subject.Raw(),
		})
		if err != nil {
			if ctx.Err() != nil {
				return domain.ChampionMediaResult{}, fmt.Errorf("champion media interrupted: %w", ctx.Err())
			}
			failures = append(failures, fmt.Sprintf("%s (%s): %v", provider.CLI, provider.Model, err))
			continue
		}
		if !answer.Found || answer.PhotoFile == "" {
			failures = append(failures, fmt.Sprintf("%s (%s): no champion portrait found", provider.CLI, provider.Model))
			continue
		}
		result, err := c.finishPortrait(ctx, provider, subject, answer)
		if err == nil {
			return result, nil
		}
		if ctx.Err() != nil {
			return domain.ChampionMediaResult{}, fmt.Errorf("champion media interrupted: %w", ctx.Err())
		}
		failures = append(failures, fmt.Sprintf("%s (%s): %v", provider.CLI, provider.Model, err))
	}

	if ctx.Err() != nil {
		return domain.ChampionMediaResult{}, fmt.Errorf("champion media interrupted: %w", ctx.Err())
	}
	if fallback := strings.TrimSpace(subject.FallbackPhoto); fallback != "" {
		destination := subject.PortraitPath()
		if err := c.crown.Crown(ctx, fallback, destination); err != nil {
			if ctx.Err() != nil {
				return domain.ChampionMediaResult{}, fmt.Errorf("champion media interrupted: %w", ctx.Err())
			}
			failures = append(failures, fmt.Sprintf("fallback: %v", err))
			return domain.ChampionMediaResult{}, errors.New("champion media failed: " + strings.Join(failures, " | "))
		}
		return domain.ChampionMediaResult{
			Path:     destination,
			Provider: fallbackProviderLabel,
		}, nil
	}
	return domain.ChampionMediaResult{}, errors.New("all configured subscription AI providers failed: " + strings.Join(failures, " | "))
}

func (c *ChampionPortraitCreator) finishPortrait(
	ctx context.Context,
	provider domain.Provider,
	subject domain.ChampionSubject,
	answer domain.ChampionPortraitAnswer,
) (domain.ChampionMediaResult, error) {
	raw := filepath.Join(subject.Raw(), answer.PhotoFile)
	if err := c.images.Check(ctx, raw); err != nil {
		return domain.ChampionMediaResult{}, fmt.Errorf("portrait check failed: %w", err)
	}
	optimized := filepath.Join(subject.Dir, championStagedFile)
	if err := c.images.Optimize(ctx, raw, optimized); err != nil {
		return domain.ChampionMediaResult{}, fmt.Errorf("portrait optimize failed: %w", err)
	}
	destination := subject.PortraitPath()
	if err := c.crown.Crown(ctx, optimized, destination); err != nil {
		return domain.ChampionMediaResult{}, fmt.Errorf("crown overlay failed: %w", err)
	}
	return domain.ChampionMediaResult{
		Path:     destination,
		Provider: provider.Label(),
		Sources:  answer.Source,
		Summary:  answer.Summary,
	}, nil
}

type CrownedPhotoCreator struct {
	crown port.CrownDecorator
}

func NewCrownedPhotoCreator(crown port.CrownDecorator) (*CrownedPhotoCreator, error) {
	if crown == nil {
		return nil, errors.New("no crown decorator configured")
	}
	return &CrownedPhotoCreator{crown: crown}, nil
}

func (c *CrownedPhotoCreator) Create(ctx context.Context, subject domain.ChampionSubject) (domain.ChampionMediaResult, error) {
	if ctx.Err() != nil {
		return domain.ChampionMediaResult{}, fmt.Errorf("champion media interrupted: %w", ctx.Err())
	}
	fallback := strings.TrimSpace(subject.FallbackPhoto)
	if fallback == "" {
		return domain.ChampionMediaResult{}, nil
	}
	if strings.TrimSpace(subject.Dir) == "" {
		return domain.ChampionMediaResult{}, errors.New("champion media needs an output folder")
	}
	destination := subject.PortraitPath()
	if err := c.crown.Crown(ctx, fallback, destination); err != nil {
		if ctx.Err() != nil {
			return domain.ChampionMediaResult{}, fmt.Errorf("champion media interrupted: %w", ctx.Err())
		}
		return domain.ChampionMediaResult{}, err
	}
	return domain.ChampionMediaResult{
		Path:     destination,
		Provider: crownedPhotoLabel,
	}, nil
}

type championPortraitRequest struct {
	Instruction string `json:"instruction"`
	Name        string `json:"name"`
	Period      string `json:"period,omitempty"`
	RawDir      string `json:"raw_dir"`
}

func championPortraitPrompt(subject domain.ChampionSubject) (string, error) {
	encoded, err := json.Marshal(championPortraitRequest{
		Instruction: championPortraitSummary,
		Name:        strings.TrimSpace(subject.Name),
		Period:      strings.TrimSpace(subject.Period),
		RawDir:      subject.Raw(),
	})
	if err != nil {
		return "", fmt.Errorf("encoding the champion portrait prompt: %w", err)
	}
	return string(encoded), nil
}
