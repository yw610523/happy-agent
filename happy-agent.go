package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"

	"github.com/cloudwego/eino-ext/components/model/ark"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
	"github.com/joho/godotenv"
	"github.com/yw610523/happy-agent/tools"
)

func init() {
	if err := godotenv.Load(); err != nil {
		log.Fatalln("Error loading .env file")
	}
}

func main() {
	ctx := context.Background()
	// 1. 实例化工具
	weatherTool := tools.NewQueryWeatherTool()

	// 初始化火山引擎 Ark Model
	arkApiKey := os.Getenv("ARK_API_KEY")
	arkModelID := os.Getenv("ARK_MODEL_ID")
	if arkApiKey == "" || arkModelID == "" {
		panic("请设置ARK_API_KEY和ARK_MODEL_ID环境变量")
	}

	temp := float32(0)
	arkModel, err := ark.NewChatModel(ctx, &ark.ChatModelConfig{
		APIKey:      arkApiKey,
		Model:       arkModelID,
		Temperature: &temp,
	})
	if err != nil {
		panic(err)
	}
	toolInfos := []*schema.ToolInfo{
		tools.QueryWeatherToolInfo(),
	}

	toolNode, err := compose.NewToolNode(ctx, &compose.ToolsNodeConfig{
		Tools: []tool.BaseTool{weatherTool},
	})
	if err != nil {
		panic(err)
	}

	systemPrompt := `你是一个专业的天气助手。
你的核心任务是帮助客户查询指定城市的天气情况, 如果客户提到了区县名称, 则查询具体区县天气, 如果只提到地市信息, 就查询地市天气, 如果什么位置都没提, 默认查询陕西省西安市天气。

请一步步思考：先提取位置信息, 再调用工具。`

	history := []*schema.Message{
		{Role: schema.System, Content: systemPrompt},
		{Role: schema.User, Content: "查询下明天的天气情况"},
	}

	// 第一次请求：让模型产生 tool_calls
	resp, err := arkModel.Generate(ctx, history, model.WithTools(toolInfos))
	if err != nil {
		log.Fatal(err)
	}

	if len(resp.ToolCalls) == 0 {
		log.Fatal("模型未生成工具调用")
	}

	// 调用工具
	for _, call := range resp.ToolCalls {
		fmt.Printf("调用工具: %s, 参数: %s\n", call.Function.Name, call.Function.Arguments)
		// 明确设置角色为Assistant
		toolMsg := &schema.Message{
			Role:      schema.Assistant,
			ToolCalls: []schema.ToolCall{call},
		}
		res, err := toolNode.Invoke(ctx, toolMsg)
		if err != nil {
			log.Printf("工具调用错误: %v", err)
			// 添加错误信息到历史，便于模型处理
			history = append(history, &schema.Message{
				Role:    schema.Tool,
				Content: fmt.Sprintf("工具调用失败: %v", err),
			})
			continue
		}
		log.Printf("工具返回结果: %+v", res) // 打印工具返回
		history = append(history, res...)
	}

	// 第二次请求：生成自然语言回答
	output, err := arkModel.Stream(ctx, history)
	if err != nil {
		log.Fatal(err)
	}

	for {
		trunk, err := output.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			panic(err)
		}
		// 2. 真正的文字回答（第二次流式返回）
		if trunk.Content != "" {
			fmt.Print(trunk.Content)
		}
	}

}
