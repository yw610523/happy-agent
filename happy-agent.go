package main

import (
	"context"
	"fmt"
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

	// ======================================================================================
	// 初始化火山引擎 Ark Model
	// ======================================================================================
	arkApiKey := os.Getenv("ARK_API_KEY")
	arkModelID := os.Getenv("ARK_MODEL_ID")
	if arkApiKey == "" || arkModelID == "" {
		panic("加载模型失败")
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

	systemPrompt := `你是一个专业的天气助手。
你的核心任务是帮助客户查询指定城市的天气情况, 如果客户提到了区县名称, 则查询具体区县天气, 如果只提到地市信息, 就查询地市天气, 如果什么位置都没提, 默认查询陕西省西安市天气。

请一步步思考：先提取位置信息, 再调用工具。`

	history := []*schema.Message{
		{Role: schema.System, Content: systemPrompt},
		{Role: schema.User, Content: "查询下明天的天气情况"},
	}

	//history := []*schema.Message{system, user}

	// 1. 第一次请求：让模型产生 tool_calls
	resp, err := arkModel.Generate(ctx, history, model.WithTools(toolInfos))
	if err != nil {
		log.Fatal(err)
	}

	// 2. 调工具
	for _, call := range resp.ToolCalls {
		res, _ := toolNode.Invoke(ctx, &schema.Message{ToolCalls: []schema.ToolCall{call}})
		history = append(history, res...) // 把工具返回追加进历史
	}

	// 3. 第二次请求：让模型用工具结果生成自然语言回答
	final, err := arkModel.Generate(ctx, history)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(final.Content)

	//output, err := arkModel.Stream(ctx, messages, model.WithTools(toolInfos))
	//if err != nil {
	//	panic(err)
	//}
	//
	//for {
	//	trunk, err := output.Recv()
	//	if errors.Is(err, io.EOF) {
	//		break
	//	}
	//	if err != nil {
	//		panic(err)
	//	}
	//
	//	// 1. 模型思考过程（第一次流式返回）
	//	if trunk.ReasoningContent != "" {
	//		fmt.Print(trunk.ReasoningContent)
	//	}
	//
	//	// 2. 真正的文字回答（第二次流式返回）
	//	if trunk.Content != "" {
	//		fmt.Print(trunk.Content)
	//	}
	//
	//	// 3. 如果想看工具调用细节（可选）
	//	if len(trunk.ToolCalls) > 0 {
	//		for _, toolCall := range trunk.ToolCalls {
	//			fmt.Printf("✓使用工具: %s\n", toolCall.Function.Name)
	//			fmt.Printf("✓参数: %s\n", toolCall.Function.Arguments)
	//			invoke, err := toolNode.Invoke(ctx, trunk)
	//			if err != nil {
	//				panic(err)
	//			}
	//			fmt.Print(invoke)
	//		}
	//	}
	//
	//	//if trunk.ToolResult != nil {
	//	//	fmt.Printf("[工具返回] %v\n", trunk.ToolResult)
	//	//}
	//}

}
