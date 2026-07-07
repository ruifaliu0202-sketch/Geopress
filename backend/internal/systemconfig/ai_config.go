package systemconfig

import (
	"context"

	"geopress/backend/internal/ai"
	"geopress/backend/internal/database"
)

const (
	AISettingKey       = "ai.runtime"
	OpenAIAPISecretKey = "ai.openai_api_key"
	GeminiAPISecretKey = "ai.gemini_api_key"
)

type AISetting struct {
	Provider            string                        `json:"provider"`
	OpenAIBaseURL       string                        `json:"openAIBaseUrl"`
	OpenAIModel         string                        `json:"openAIModel"`
	EmbeddingProvider   string                        `json:"embeddingProvider"`
	EmbeddingModel      string                        `json:"embeddingModel"`
	EmbeddingDimensions int                           `json:"embeddingDimensions"`
	RequestTimeout      int                           `json:"requestTimeoutSeconds"`
	GenerationPipeline  ai.GenerationPipelineSettings `json:"generationPipeline"`
	EnableMockFallback  bool                          `json:"enableMockFallback"`
}

func LoadAIConfig(ctx context.Context, db *database.DB, fallback ai.Config) (ai.Config, error) {
	if db == nil || db.SQL() == nil {
		return fallback, nil
	}

	cfg := fallback
	var setting AISetting
	found, err := db.SystemSetting(ctx, AISettingKey, &setting)
	if err != nil {
		return ai.Config{}, err
	}
	if found {
		cfg.Provider = setting.Provider
		cfg.OpenAIBaseURL = setting.OpenAIBaseURL
		cfg.OpenAIModel = setting.OpenAIModel
		cfg.EmbeddingProvider = setting.EmbeddingProvider
		cfg.EmbeddingModel = setting.EmbeddingModel
		cfg.EmbeddingDimensions = setting.EmbeddingDimensions
		cfg.RequestTimeout = setting.RequestTimeout
		cfg.GenerationPipeline = setting.GenerationPipeline
	}

	if secret, ok, err := db.SystemSecret(ctx, OpenAIAPISecretKey); err != nil {
		return ai.Config{}, err
	} else if ok {
		cfg.OpenAIAPIKey = secret
	}
	if secret, ok, err := db.SystemSecret(ctx, GeminiAPISecretKey); err != nil {
		return ai.Config{}, err
	} else if ok {
		cfg.GeminiAPIKey = secret
	}
	return cfg, nil
}

func SaveAIConfig(ctx context.Context, db *database.DB, cfg ai.Config, clearAPIKey bool, clearEmbeddingAPIKey bool, updatedBy string) error {
	if db == nil || db.SQL() == nil {
		return nil
	}

	setting := AISetting{
		Provider:            cfg.Provider,
		OpenAIBaseURL:       cfg.OpenAIBaseURL,
		OpenAIModel:         cfg.OpenAIModel,
		EmbeddingProvider:   cfg.EmbeddingProvider,
		EmbeddingModel:      cfg.EmbeddingModel,
		EmbeddingDimensions: cfg.EmbeddingDimensions,
		RequestTimeout:      cfg.RequestTimeout,
		GenerationPipeline:  cfg.GenerationPipeline,
		EnableMockFallback:  true,
	}
	if err := db.UpsertSystemSetting(ctx, AISettingKey, setting, "json", "AI provider, model and generation pipeline runtime settings.", updatedBy); err != nil {
		return err
	}
	if clearAPIKey {
		if err := db.DeleteSystemSecret(ctx, OpenAIAPISecretKey); err != nil {
			return err
		}
	} else if cfg.OpenAIAPIKey != "" {
		if err := db.UpsertSystemSecret(ctx, OpenAIAPISecretKey, cfg.OpenAIAPIKey, "db", "OpenAI-compatible provider API key.", updatedBy); err != nil {
			return err
		}
	}
	if clearEmbeddingAPIKey {
		if err := db.DeleteSystemSecret(ctx, GeminiAPISecretKey); err != nil {
			return err
		}
	} else if cfg.GeminiAPIKey != "" {
		if err := db.UpsertSystemSecret(ctx, GeminiAPISecretKey, cfg.GeminiAPIKey, "db", "Gemini embedding provider API key.", updatedBy); err != nil {
			return err
		}
	}
	return nil
}

func SeedAIConfigIfMissing(ctx context.Context, db *database.DB, cfg ai.Config) error {
	if db == nil || db.SQL() == nil {
		return nil
	}

	var setting AISetting
	found, err := db.SystemSetting(ctx, AISettingKey, &setting)
	if err != nil {
		return err
	}
	if found {
		if cfg.OpenAIAPIKey != "" {
			if _, ok, err := db.SystemSecret(ctx, OpenAIAPISecretKey); err != nil {
				return err
			} else if !ok {
				if err := db.UpsertSystemSecret(ctx, OpenAIAPISecretKey, cfg.OpenAIAPIKey, "db", "OpenAI-compatible provider API key.", ""); err != nil {
					return err
				}
			}
		}
		if cfg.GeminiAPIKey != "" {
			if _, ok, err := db.SystemSecret(ctx, GeminiAPISecretKey); err != nil {
				return err
			} else if !ok {
				return db.UpsertSystemSecret(ctx, GeminiAPISecretKey, cfg.GeminiAPIKey, "db", "Gemini embedding provider API key.", "")
			}
		}
		return nil
	}

	return SaveAIConfig(ctx, db, cfg, false, false, "")
}
