package models

import (
	"context"
	"log"

	"github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/joho/godotenv"
	"github.com/yw610523/happy-agent/utils"
)

func init() {
	if err := godotenv.Load(); err != nil {
		log.Fatalln("Error loading .env!")
	}
}

func NewDeepSeekChatModel(ctx context.Context) *openai.ChatModel {
	model, err := openai.NewChatModel(ctx, &openai.ChatModelConfig{
		APIKey:  utils.GetEnv("DEEPSEEK_API_KEY"), // DeepSeek API Key
		BaseURL: "https://api.deepseek.com/v1",    // DeepSeek 兼容域名
		Model:   "deepseek-chat",                  // 默认模型（可动态替换）
	})
	if err != nil {
		panic(err)
	}
	return model
}
