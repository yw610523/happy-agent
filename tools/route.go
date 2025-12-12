package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
	"github.com/cloudwego/eino/schema"
	"github.com/joho/godotenv"
)

func init() {
	if err := godotenv.Load(); err != nil {
		log.Fatalln("Error loading .env!")
	}
}

type RouteParam struct {
	Origin      string `json:"origin"`
	Destination string `json:"destination"`
	Waypoints   string `json:"waypoints"`
}

func RouteToolInfo() *schema.ToolInfo {
	return &schema.ToolInfo{
		Name: "plan_ebike_route",
		Desc: "规划电动车骑行路径，计算距离和时间",
		ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
			"origin": {
				Type:     schema.String,
				Desc:     "起点坐标，格式：lon,lat",
				Required: true,
			},
			"destination": {
				Type:     schema.String,
				Desc:     "终点坐标，格式：lon,lat",
				Required: true,
			},
			"waypoints": {
				Type:     schema.String,
				Desc:     "途径点坐标串，默认支持1个有序途径点。多个途径点坐标按顺序以英文分号;分隔。最大支持16个途经点。",
				Required: false,
			},
		}),
	}
}

type AmapRouteResponse struct {
	Status string `json:"status"`
	Route  struct {
		Paths []struct {
			Distance string `json:"distance"`
			Duration string `json:"duration"`
		} `json:"paths"`
	} `json:"route"`
}

func Route(ctx context.Context, param RouteParam) (*AmapRouteResponse, error) {
	// 1. 从环境变量中获取高德地图API密钥
	apiKey := os.Getenv("AMAP_WEB_API_KEY")
	if apiKey == "" {
		return nil, fmt.Errorf("AMAP_WEB_API_KEY not found in environment variables")
	}

	// 2. 构建URL
	origin := param.Origin
	dest := param.Destination
	wayPoints := param.Waypoints
	url := fmt.Sprintf("https://restapi.amap.com/v5/direction/driving?key=%s&origin=%s&destination=%s&waypoints=%s&show_fields=cost&strategy=38",
		apiKey, origin, dest, wayPoints)
	resp, err := http.Get(url)
	if err != nil {
		return nil, err
	}
	defer func(Body io.ReadCloser) {
		if err := Body.Close(); err != nil {
			log.Fatal(err)
		}
	}(resp.Body)

	body, _ := io.ReadAll(resp.Body)
	var amapResp AmapRouteResponse

	if err = json.Unmarshal(body, &amapResp); err != nil {
		errMsg := fmt.Sprintf("Failed to parse response body: %s, error: %v", string(body), err)
		return nil, errors.New(errMsg)
	}

	if amapResp.Status != "1" || len(amapResp.Route.Paths) == 0 {
		return &amapResp, nil
	}
	return &amapResp, nil
}

// NewPlanEbikeRouteTool 创建电动车路线规划工具实例
func NewPlanEbikeRouteTool() tool.InvokableTool {
	return utils.NewTool(RouteToolInfo(), Route)
}
