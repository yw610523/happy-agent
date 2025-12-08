package tools

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
	"github.com/cloudwego/eino/schema"
	_ "github.com/eino-contrib/jsonschema"
	"github.com/joho/godotenv"
)

type AmapWeatherRequestParam struct {
	Adcode     string `json:"adcode"` // 区域编码
	Extensions string `json:"extensions"`
	Output     string `json:"output"`
}

// AmapWeatherResponse 高德天气查询响应结构体（适配API返回格式）
type AmapWeatherResponse struct {
	Status   string     `json:"status"`   // 状态码：1=成功，0=失败
	Info     string     `json:"info"`     // 状态信息
	Infocode string     `json:"infocode"` // 状态码说明（10000=成功）
	Count    string     `json:"count"`    // 返回结果总数
	Lives    []struct { // 实况天气数据（extensions=base时返回）
		Province      string `json:"province"`      // 省份名
		City          string `json:"city"`          // 城市名
		Adcode        string `json:"adcode"`        // 区域编码
		Weather       string `json:"weather"`       // 天气现象（如：晴、阴）
		Temperature   string `json:"temperature"`   // 实时气温（℃）
		Winddirection string `json:"winddirection"` // 风向
		Windpower     string `json:"windpower"`     // 风力（级）
		Humidity      string `json:"humidity"`      // 空气湿度（%）
		Reporttime    string `json:"reporttime"`    // 数据发布时间
	} `json:"lives"`
	Forecast []struct { // 预报天气数据（extensions=all时返回）
		Province   string     `json:"province"`   // 省份名
		City       string     `json:"city"`       // 城市名
		Adcode     string     `json:"adcode"`     // 区域编码
		Reporttime string     `json:"reporttime"` // 预报发布时间
		Casts      []struct { // 预报数据（当天、第二天、第三天）
			Date         string `json:"date"`         // 日期（YYYY-MM-DD）
			Week         string `json:"week"`         // 星期几
			Dayweather   string `json:"dayweather"`   // 白天天气
			Nightweather string `json:"nightweather"` // 夜间天气
			Daytemp      string `json:"daytemp"`      // 白天温度（℃）
			Nighttemp    string `json:"nighttemp"`    // 夜间温度（℃）
			Daywind      string `json:"daywind"`      // 白天风向
			Nightwind    string `json:"nightwind"`    // 夜间风向
			Daypower     string `json:"daypower"`     // 白天风力（级）
			Nightpower   string `json:"nightpower"`   // 夜间风力（级）
		} `json:"casts"`
	} `json:"forecast"`
}

func init() {
	if err := godotenv.Load(); err != nil {
		log.Fatalln("Error loading .env!")
	}
}

func queryWeather(_ context.Context, param AmapWeatherRequestParam) (*AmapWeatherResponse, error) {
	amapKey := os.Getenv("AMAP_WEB_API_KEY")
	if amapKey == "" {
		panic("AMAP_WEB_API_KEY environment variable not set")
	}

	// 5. 调用高德天气API
	output := param.Output
	apiURL := fmt.Sprintf(
		"https://restapi.amap.com/v3/weather/weatherInfo?key=%s&city=%s&extensions=%s&output=%s",
		amapKey, param.Adcode, param.Extensions, output,
	)

	resp, err := http.Get(apiURL)
	if err != nil {
		errMsg := fmt.Sprintf("高德天气API调用失败：%v", err)
		return nil, errors.New(errMsg)
	}
	defer func(Body io.ReadCloser) {
		if err := Body.Close(); err != nil {
			log.Printf("关闭API响应体失败：%v", err)
		}
	}(resp.Body)

	// 6. 解析API响应
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		errMsg := fmt.Sprintf("读取API响应失败：%v", err)
		return nil, errors.New(errMsg)
	}

	// 初始化接收变量（必须为指针）

	// JSON格式解析
	var weatherResp AmapWeatherResponse
	// 若请求XML格式，直接返回原始响应
	if output == "XML" {
		resultMsg := fmt.Sprintf("天气查询完成（XML格式）\n数据发布时间：%s\n原始响应：\n%s",
			time.Now().Format("2006-01-02 15:04:05"), string(body))
		log.Println(resultMsg)
		// 反序列化
		err := xml.Unmarshal(body, &weatherResp)
		if err != nil {
			errMsg := fmt.Sprintf("XML 反序列化失败：%v\n", err)
			return nil, errors.New(errMsg)
		}
	} else {
		if err := json.Unmarshal(body, &weatherResp); err != nil {
			errMsg := fmt.Sprintf("解析JSON响应失败：%v（原始响应：%s）", err, string(body))
			return nil, errors.New(errMsg)
		}
	}

	// 7. 处理API响应状态
	if weatherResp.Status != "1" || weatherResp.Infocode != "10000" {
		errMsg := fmt.Sprintf(
			"天气查询失败\n状态码：%s\n错误信息：%s（%s）\n原始响应：%s",
			weatherResp.Status, weatherResp.Info, weatherResp.Infocode, string(body),
		)
		return nil, errors.New(errMsg)
	}
	return &weatherResp, nil
}

func QueryWeatherToolInfo() *schema.ToolInfo {
	return &schema.ToolInfo{
		Name: "query_weather",
		Desc: "查询指定城市的天气信息，支持实况天气和未来3天预报",
		ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
			/*
				城市编码表 https://a.amap.com/lbs/static/code_resource/AMap_adcode_citycode.zip
				中文名	adcode	citycode
				西安市	610100	029
				新城区	610102	029
				碑林区	610103	029
				莲湖区	610104	029
				灞桥区	610111	029
				未央区	610112	029
				雁塔区	610113	029
				阎良区	610114	029
				临潼区	610115	029
				长安区	610116	029
				高陵区	610117	029
				鄠邑区	610118	029
				蓝田县	610122	029
				周至县	610124	029
			*/
			"adcode": {
				Type:     schema.String,
				Required: true,
				Desc:     "城市编码（adcode），可参考高德城市编码表，例：610104（西安莲湖区）、610102（西安新城区）",
			},
			"extensions": {
				Type: schema.String,
				Desc: "气象类型：base=实况天气（默认），all=未来3天预报+实况天气",
			},
			"output": {
				Type: schema.String,
				Desc: "返回格式：JSON（默认）、XML，建议使用JSON",
			},
		}),
	}
}

func NewQueryWeatherTool() tool.InvokableTool {
	return utils.NewTool(QueryWeatherToolInfo(), queryWeather)
}
