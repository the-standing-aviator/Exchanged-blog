package config

import (
	"log"
	"os"
	"strings"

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

	// 环境变量覆盖：DB_HOST 覆盖 database.host，REDIS_ADDR 覆盖 redis.addr，依此类推。
	//
	// 为什么需要：config.yml 里写的是 127.0.0.1 / localhost，适用于本地开发；
	// 但在 Docker 容器里，数据库是另一个容器（服务名 mysql / redis），
	// 必须用环境变量覆盖。这样同一份镜像可以在任何环境运行。
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	viper.AutomaticEnv()

	// 显式绑定：AutomaticEnv 只能覆盖「已存在于配置文件」的键，
	// 对配置文件里没有的键（如未来新增的配置项）需要显式 BindEnv。
	bindEnvs()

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

// bindEnvs 显式绑定可能通过环境变量覆盖的配置项。
// 虽然 AutomaticEnv 已经能处理大部分场景，但显式绑定更可靠，
// 也让「哪些配置支持环境变量覆盖」一目了然。
func bindEnvs() {
	envBindings := map[string]string{
		"app.port":        "APP_PORT",
		"database.host":   "DB_HOST",
		"database.port":   "DB_PORT",
		"database.user":   "DB_USER",
		"database.name":   "DB_NAME",
		"redis.addr":      "REDIS_ADDR",
		"redis.db":        "REDIS_DB",
		"jwt.expireHours": "JWT_EXPIRE_HOURS",
	}
	for key, env := range envBindings {
		if err := viper.BindEnv(key, env); err != nil {
			log.Printf("[warn] bind env %s failed: %v", env, err)
		}
	}
}

// getEnv 读取环境变量，未设置时返回默认值
func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
