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
	fmt.Println("我可以为您提供天气查询、药品销售数据查询和电动车路线规划服务")
	fmt.Println("当前默认定位：陕西省西安市")
	fmt.Println("支持的模型：ark、deepseek")
	fmt.Println("请输入您的问题，或输入 'exit' 退出")
	fmt.Println()

	ctx := context.Background()

	// 1. 实例化工具
	weatherTool := tools.NewQueryWeatherTool()
	salesTool := tools.NewQuerySalesTool()
	routeTool := tools.NewPlanEbikeRouteTool() // 添加新的路由工具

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
		tools.RouteToolInfo(),
	}

	chatModel, err = chatModel.WithTools(toolInfos)
	if err != nil {
		panic(err)
	}

	toolNode, err := compose.NewToolNode(ctx, &compose.ToolsNodeConfig{
		Tools: []tool.BaseTool{weatherTool, salesTool, routeTool},
	})
	if err != nil {
		panic(err)
	}

	// 修改systemPrompt，添加当前时间信息和路由工具说明
	systemPrompt := `你是一个专业的助手，可以提供天气查询、药品销售数据查询和电动车路线规划服务。
	
	重要时间提示：当前年份是` + time.Now().Format("2006") + `年，当前日期是` + time.Now().Format("2006-01-02") + `。
	
	对于天气查询：
	- 帮助客户查询指定城市的天气情况, 如果客户提到了区县名称, 则查询具体区县天气, 如果只提到地市信息, 就查询地市天气, 如果什么位置都没提, 默认查询陕西省西安市天气。
	
	对于销售数据查询：
	- 帮助客户查询药品销售明细，支持按城市筛选，按销量排序。
	- 如果没有指定城市，默认查询西安市的销售数据。
	- 支持按日期范围过滤销售数据。
	- 销售记录中包含店铺的地理坐标信息（location字段），格式为lon,lat。
	
	对于电动车路线规划：
	- 帮助客户规划电动车骑行路径，计算距离和时间。
	- 需要用户提供起点坐标和终点坐标，格式为lon,lat。
	- 可选提供途经点坐标，多个途经点用英文分号分隔。
	
	处理复杂请求的流程：
	1. 首先理解用户的完整需求
	2. 分解需求为多个步骤，确定需要使用的工具
	3. 按顺序调用工具：
	   - 先调用销售数据查询工具获取销售记录
	   - 从销售记录中提取店铺坐标信息
	   - 然后调用路线规划工具生成路线
	4. 综合所有工具的结果，生成最终回答
	
	示例请求处理：
	用户：查询刘敏娇最近3天的销售记录，在记录中找到相近的店铺并规划路径
	步骤1：调用销售数据查询工具，参数包括sales_rep=["刘敏娇"]，start_date和end_date设置为最近3天
	步骤2：从销售记录中提取location字段的坐标信息
	步骤3：调用路线规划工具，使用提取的坐标作为起点、终点或途经点
	步骤4：综合销售数据和路线规划结果生成回答
	
	请根据用户的需求调用相应的工具，确保完整处理用户的所有请求。`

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
		question = "查询刘敏娇12月10日的销售记录，在记录中找到相近的店铺并规划路径"
	}

	history := []*schema.Message{
		{Role: schema.System, Content: systemPrompt},
		{Role: schema.User, Content: question},
	}

	// 工具调用循环
	for {
		// 请求模型生成响应（可能包含工具调用或直接回答）
		resp, err := chatModel.Generate(ctx, history)
		if err != nil {
			log.Fatal(err)
		}

		// 如果没有工具调用，说明模型准备直接回答用户
		if len(resp.ToolCalls) == 0 {
			// 如果有内容，直接作为回答
			if resp.Content != "" {
				fmt.Println(resp.Content)
			}
			break
		}

		// 创建完整的Assistant消息
		assistantMsg := &schema.Message{
			Role:      schema.Assistant,
			Content:   resp.Content,
			ToolCalls: resp.ToolCalls,
		}

		// 将包含tool_calls的Assistant消息添加到history中
		history = append(history, assistantMsg)

		// 处理每个工具调用
		for _, call := range resp.ToolCalls {
			fmt.Printf("调用工具: %s, 参数: %s\n", call.Function.Name, call.Function.Arguments)

			// 为每个工具调用创建单独的消息
			singleToolCallMsg := &schema.Message{
				Role:      schema.Assistant,
				ToolCalls: []schema.ToolCall{call},
			}

			// 调用工具
			res, err := toolNode.Invoke(ctx, singleToolCallMsg)
			if err != nil {
				log.Printf("工具调用错误: %v", err)
				// 添加错误信息到历史，便于模型处理
				history = append(history, &schema.Message{
					Role:       schema.Tool,
					Content:    fmt.Sprintf("工具调用失败: %v", err),
					ToolCallID: call.ID,
				})
				continue
			}
			log.Printf("工具返回结果: %+v", res)

			// 处理工具响应消息，确保包含tool_call_id
			for i, _ := range res {
				res[i].ToolCallID = call.ID
			}
			// 将工具响应消息添加到history中
			history = append(history, res...)
		}
	}

	// 最后生成自然语言回答
	log.Printf("最后请求前的历史消息长度: %d", len(history))
	if len(history) > 3 {
		log.Printf("最后3条历史消息: %+v", history[len(history)-3:])
	}

	// 添加超时控制，避免无限等待
	ctxWithTimeout, cancel := context.WithTimeout(ctx, 3*60*time.Second)
	defer cancel()

	log.Println("开始最后请求，生成自然语言回答...")
	output, err := chatModel.Stream(ctxWithTimeout, history)
	if err != nil {
		log.Fatalf("最后请求失败: %v", err)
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

	log.Println("")
	log.Println("程序正常结束")
}
