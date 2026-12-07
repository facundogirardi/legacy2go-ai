package translator

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// DefaultModel es el modelo de Claude que se usa si no se indica otro.
const DefaultModel = "claude-opus-5-5"

// Claude implementa Model usando la API de Anthropic.
type Claude struct {
	client anthropic.Client
	model  string
	effort anthropic.BetaOutputConfigEffort
}

// NewClaude crea el cliente. Toma credenciales de ANTHROPIC_API_KEY o de `ant auth login`.
// effort: low, medium, high, xhigh o max (vacío = high).
func NewClaude(model, effort string) *Claude {
	if model == "" {
		model = DefaultModel
	}
	if effort == "" {
		effort = "high"
	}
	return &Claude{
		client: anthropic.NewClient(),
		model:  model,
		effort: anthropic.BetaOutputConfigEffort(effort),
	}
}

// Complete envía el pedido en streaming (las traducciones pueden ser largas) y devuelve el texto final.
func (c *Claude) Complete(ctx context.Context, system, user string) (string, error) {
	stream := c.client.Beta.Messages.NewStreaming(ctx, anthropic.BetaMessageNewParams{
		Model:        anthropic.Model(c.model),
		MaxTokens:    64000,
		System:       []anthropic.BetaTextBlockParam{{Text: system, CacheControl: anthropic.NewBetaCacheControlEphemeralParam()}},
		OutputConfig: anthropic.BetaOutputConfigParam{Effort: c.effort},
		Messages: []anthropic.BetaMessageParam{
			anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(user)),
		},
		// Si un clasificador de seguridad rechaza el pedido, la API lo reintenta con otro modelo.
		Fallbacks: anthropic.BetaFallbacksParamOfDefault(),
		Betas:     []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
	})

	msg := anthropic.BetaMessage{}
	for stream.Next() {
		if err := msg.Accumulate(stream.Current()); err != nil {
			return "", err
		}
	}
	if err := stream.Err(); err != nil {
		var apierr *anthropic.Error
		if errors.As(err, &apierr) {
			switch apierr.StatusCode {
			case 401:
				return "", fmt.Errorf("credenciales inválidas: ejecutá `ant auth login` o definí ANTHROPIC_API_KEY: %w", err)
			case 429:
				return "", fmt.Errorf("límite de uso alcanzado, reintentá más tarde: %w", err)
			}
		}
		return "", err
	}

	switch msg.StopReason {
	case anthropic.BetaStopReasonRefusal:
		return "", errors.New("el modelo rechazó el pedido")
	case anthropic.BetaStopReasonMaxTokens:
		return "", errors.New("la respuesta se cortó por longitud; dividí el programa en partes")
	}

	var sb strings.Builder
	for _, block := range msg.Content {
		if t, ok := block.AsAny().(anthropic.BetaTextBlock); ok {
			sb.WriteString(t.Text)
		}
	}
	return sb.String(), nil
}
