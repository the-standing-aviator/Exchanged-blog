package config

import (
	"log"
	"os"

	"github.com/joho/godotenv"
	"github.com/spf13/viper"
)

type Config struct {
	App struct {
		Name string
		Port string
	}
	Database struct {
		Host         string
		Port         string
		User         string
		Name         string
		MaxIdleConns int
		MaxOpenConns int
	}
	Redis struct {
		Addr string
		DB   int
	}
	JWT struct {
		Secret      string
		ExpireHours int
	}
}

var AppConfig *Config

func InitConfig() {
	// 加载 .env（若存在），用于本地开发注入敏感配置；文件不存在则忽略
	_ = godotenv.Load()

	viper.SetConfigName("config")
	viper.SetConfigType("yml")
	viper.AddConfigPath("./config")
	if err := viper.ReadInConfig(); err != nil {
		log.Fatalf("Error reading config file: %v", err)
	}

	AppConfig = &Config{}
	if err := viper.Unmarshal(AppConfig); err != nil {
		log.Fatalf("unable to decode into struct: %v", err)
	}

	// 敏感信息从环境变量读取，不写入配置文件、不进仓库
	AppConfig.JWT.Secret = getEnv("JWT_SECRET", "")
	if AppConfig.JWT.Secret == "" {
		log.Fatal("JWT_SECRET environment variable is not set")
	}

	initDB()
	initRedis()
}

// getEnv 读取环境变量，未设置时返回默认值
func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
