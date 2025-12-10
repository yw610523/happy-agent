package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"time"

	"github.com/cloudwego/eino-ext/components/model/ark"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
	"github.com/joho/godotenv"
	"github.com/yw610523/happy-agent/models"
	"github.com/yw610523/happy-agent/tools"
)

func init() {
	if err := godotenv.Load(); err != nil {
		log.Fatalln("Error loading .env file")
	}
}

func main() {
	// 打印欢迎语
	fmt.Println("=====================================")
	fmt.Println("欢迎使用 Happy Agent 助手")
	fmt.Println("=====================================")
	fmt.Println("我可以为您提供天气查询和药品销售数据查询服务")
	fmt.Println("当前默认定位：陕西省西安市")
	fmt.Println("支持的模型：ark、deepseek")
	fmt.Println("请输入您的问题，或输入 'exit' 退出")
	fmt.Println()

	ctx := context.Background()

	// 1. 实例化工具
	weatherTool := tools.NewQueryWeatherTool()
	salesTool := tools.NewQuerySalesTool()

	// 2. 动态选择模型
	// 从环境变量获取默认模型，默认使用ark
	defaultModel := os.Getenv("DEFAULT_MODEL")
	if defaultModel == "" {
		defaultModel = "ark"
	}

	// 初始化模型
	var chatModel model.ToolCallingChatModel
	var err error

	switch defaultModel {
	case "ark":
		// 初始化火山引擎 Ark Model
		arkApiKey := os.Getenv("ARK_API_KEY")
		arkModelID := os.Getenv("ARK_MODEL_ID")
		if arkApiKey == "" || arkModelID == "" {
			panic("请设置ARK_API_KEY和ARK_MODEL_ID环境变量")
		}

		temp := float32(0)
		chatModel, err = ark.NewChatModel(ctx, &ark.ChatModelConfig{
			APIKey:      arkApiKey,
			Model:       arkModelID,
			Temperature: &temp,
		})
		if err != nil {
			panic(err)
		}
		fmt.Printf("已加载模型：火山引擎 Ark (模型ID: %s)\n", arkModelID)

	case "deepseek":
		// 初始化DeepSeek模型
		chatModel = models.NewDeepSeekChatModel(ctx)
		fmt.Println("已加载模型：DeepSeek (deepseek-chat)")

	default:
		panic(fmt.Sprintf("不支持的模型类型：%s", defaultModel))
	}

	toolInfos := []*schema.ToolInfo{
		tools.QueryWeatherToolInfo(),
		tools.QuerySalesToolInfo(),
	}

	chatModel, err = chatModel.WithTools(toolInfos)
	if err != nil {
		panic(err)
	}

	toolNode, err := compose.NewToolNode(ctx, &compose.ToolsNodeConfig{
		Tools: []tool.BaseTool{weatherTool, salesTool},
	})
	if err != nil {
		panic(err)
	}

	// 修改systemPrompt，添加当前时间信息
	systemPrompt := `你是一个专业的助手，可以提供天气查询和药品销售数据查询服务。
	
	重要时间提示：当前年份是` + time.Now().Format("2006") + `年，当前日期是` + time.Now().Format("2006-01-02") + `。
	
	对于天气查询：
	- 帮助客户查询指定城市的天气情况, 如果客户提到了区县名称, 则查询具体区县天气, 如果只提到地市信息, 就查询地市天气, 如果什么位置都没提, 默认查询陕西省西安市天气。
	
	对于销售数据查询：
	- 帮助客户查询药品销售明细，支持按城市筛选，按销量排序。
	- 如果没有指定城市，默认查询西安市的销售数据。
	- 支持按日期范围过滤销售数据。
	请根据用户的需求调用相应的工具。`

	// 获取用户输入
	var question string
	fmt.Print("您的问题：")
	fmt.Scanln(&question)

	// 检查是否退出
	if question == "exit" {
		fmt.Println("感谢使用，再见！")
		return
	}

	if question == "" {
		question = "查询刘敏娇近期销售数据并总结"
	}

	history := []*schema.Message{
		{Role: schema.System, Content: systemPrompt},
		{Role: schema.User, Content: question},
	}

	// 第一次请求：让模型产生 tool_calls
	resp, err := chatModel.Generate(ctx, history)
	if err != nil {
		log.Fatal(err)
	}

	if len(resp.ToolCalls) == 0 {
		log.Fatal("模型未生成工具调用")
	}

	// 调用工具
	for _, call := range resp.ToolCalls {
		fmt.Printf("调用工具: %s, 参数: %s\n", call.Function.Name, call.Function.Arguments)
		// 明确设置角色为Assistant的工具调用消息
		assistantToolCallMsg := &schema.Message{
			Role:      schema.Assistant,
			ToolCalls: []schema.ToolCall{call},
		}
		// 1. 先将包含tool_calls的Assistant消息添加到history中
		history = append(history, assistantToolCallMsg)

		// 调用工具
		res, err := toolNode.Invoke(ctx, assistantToolCallMsg)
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
		// 2. 再将工具响应消息添加到history中
		history = append(history, res...)
	}

	// 第二次请求前，打印历史消息长度和最后几条消息，用于调试
	log.Printf("第二次请求前的历史消息长度: %d", len(history))
	if len(history) > 3 {
		log.Printf("最后3条历史消息: %+v", history[len(history)-3:])
	}

	// 第二次请求：生成自然语言回答
	// 添加超时控制，避免无限等待
	// 增加超时时间到3分钟
	ctxWithTimeout, cancel := context.WithTimeout(ctx, 3*60*time.Second)
	defer cancel()

	log.Println("开始第二次请求，生成自然语言回答...")
	output, err := chatModel.Stream(ctxWithTimeout, history)
	if err != nil {
		log.Fatalf("第二次请求失败: %v", err)
	}

	log.Println("开始接收流式响应...")
	for i := 0; ; i++ {
		trunk, err := output.Recv()
		if err != nil {
			if errors.Is(err, io.EOF) {
				fmt.Println("")
				log.Println("收到EOF信号，流式响应结束")
				break
			}
			if errors.Is(err, context.DeadlineExceeded) {
				deadline, isOk := ctxWithTimeout.Deadline()
				if !isOk {
					log.Fatalf("获取截止时间失败: %v", err)
				}
				log.Fatalf("接收流式响应超时（%s），请检查网络连接或增加超时时间", time.Until(deadline))
			}
			log.Fatalf("接收流式响应失败: %v", err)
		}

		// 只在调试模式下打印完整的响应片段（默认注释掉）
		// log.Printf("接收到响应片段 #%d: %+v", i, trunk)

		// 简化日志：只打印有内容的字段
		var logParts []string
		if trunk.Content != "" {
			logParts = append(logParts, fmt.Sprintf("content='%s'", trunk.Content))
		}
		if trunk.ReasoningContent != "" {
			// 只记录非空且非单个字符的推理内容，避免大量"+"和"1"等无意义字符
			if len(trunk.ReasoningContent) > 1 {
				logParts = append(logParts, fmt.Sprintf("reasoning='%s'", trunk.ReasoningContent))
			}
		}
		if trunk.ResponseMeta.FinishReason != "" {
			logParts = append(logParts, fmt.Sprintf("finish_reason='%s'", trunk.ResponseMeta.FinishReason))
		}

		// 只有当有实际内容时才打印日志
		if len(logParts) > 0 {
			// log.Printf("响应片段 #%d: %s", i, strings.Join(logParts, ", "))
		}

		// 2. 真正的文字回答（第二次流式返回）
		if trunk.Content != "" {
			fmt.Print(trunk.Content)
		}

		// 打印推理内容（只打印有意义的内容）
		if trunk.ReasoningContent != "" && len(trunk.ReasoningContent) > 1 {
			fmt.Print(trunk.ReasoningContent)
		}
	}
	fmt.Println("")
	log.Println("程序正常结束")
}
