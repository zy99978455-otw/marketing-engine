package util

import (
	"errors"

	"github.com/spf13/viper"
)

type Config struct {
	Environment       string   `mapstructure:"ENVIRONMENT"`
	AllowedOrigins    []string `mapstructure:"ALLOWED_ORIGINS"`
	DBURL             string   `mapstructure:"DB_URL"`
	MigrationURL      string   `mapstructure:"MIGRATION_URL"`
	HTTPServerAddress string   `mapstructure:"HTTP_SERVER_ADDRESS"`
}

func LoadConfig(path string) (config Config, err error) {
	v := viper.New()
	v.AddConfigPath(path)
	v.SetConfigName("app")
	v.SetConfigType("env")

	// 显式绑定环境变量，确保 CI/容器内无 app.env 文件时也能正常读取
	_ = v.BindEnv("ENVIRONMENT")
	_ = v.BindEnv("ALLOWED_ORIGINS")
	_ = v.BindEnv("DB_URL")
	_ = v.BindEnv("MIGRATION_URL")
	_ = v.BindEnv("HTTP_SERVER_ADDRESS")

	v.AutomaticEnv()

	err = v.ReadInConfig()
	if err != nil {
		var notFoundErr viper.ConfigFileNotFoundError
		if !errors.As(err, &notFoundErr) {
			return
		}
	}

	err = v.Unmarshal(&config)
	if err != nil {
		return
	}
	if config.DBURL == "" {
		return config, errors.New("DB_URL is empty: please set DB_URL in app.env or env vars")
	}
	return config, nil
}
