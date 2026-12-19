package config

import (
	"fmt"
	"os"

	"github.com/disgoorg/snowflake/v2"
	"github.com/pelletier/go-toml/v2"
)

type Config struct {
	Bot        BotConfig        `toml:"bot"`
	Moderation ModerationConfig `toml:"moderation"`
}

type BotConfig struct {
	Token   string       `toml:"bot_token"`
	GuildID snowflake.ID `toml:"guild_id"`
}

type ModerationConfig struct {
	CacheSize                int      `toml:"cache_size"`
	SpamTimeout              int      `toml:"spam_timeout_count"`
	ExtraSpamRegex           []string `toml:"spam_regex"`
	LogChannel               string   `toml:"log_channel"`
	TrapChannel              string   `toml:"trap_channel"`
	MultiChannelSpamCooldown int      `toml:"multichannel_cooldown"`
}

var Cfg Config

func LoadConfig(path string) (Config, error) {
	file, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("failed to open config: %w", err)
	}
	defer file.Close()

	if err = toml.NewDecoder(file).DisallowUnknownFields().Decode(&Cfg); err != nil {
		return Config{}, fmt.Errorf("failed to decode config: %w", err)
	}
	return Cfg, nil
}
