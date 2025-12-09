package tools

import (
	"context"
	"database/sql"
	"fmt"
	"log"

	happyUtil "github.com/yw610523/happy-agent/utils"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
	"github.com/cloudwego/eino/schema"
	"github.com/joho/godotenv"
	"github.com/toon-format/toon-go"

	_ "github.com/go-sql-driver/mysql"
)

// SaleRecord 对应视图 happy.medicine_sale_summary 的结构
type SaleRecord struct {
	StoreName string  `json:"store_name"`
	Location  string  `json:"location"`
	SaleTotal float64 `json:"sale_total"`
	Medicine  string  `json:"medicine"`
	City      string  `json:"city"`
	District  string  `json:"district"`
	SalesRep  string  `json:"sales_rep"`
}

func init() {
	if err := godotenv.Load(); err != nil {
		log.Fatalln("Error loading .env!")
	}
}

type QuerySalesParams struct {
	City      string   `json:"city"`
	SortBy    string   `json:"sort_by"`
	Order     string   `json:"order"`
	Limit     int      `json:"limit"`
	StartDate string   `json:"start_date"`
	EndDate   string   `json:"end_date"`
	SalesRep  []string `json:"sales_rep"`
}

func QuerySalesToolInfo() *schema.ToolInfo {
	return &schema.ToolInfo{
		Name: "query_sales_data",
		Desc: "查询药品销售明细。支持按城市筛选，按销量排序和日期范围过滤。",
		ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
			"city": {
				Type: schema.String,
				Desc: "城市名称，如 '西安市'",
			},
			"sort_by": {
				Type: schema.String,
				Desc: "排序字段: sale_total 或 sale_date",
			},
			"order": {
				Type: schema.String,
				Desc: "排序方式: ASC 或 DESC, 默认为DESC",
			},
			"sales_rep": {
				Type: schema.Array,
				ElemInfo: &schema.ParameterInfo{
					Type: schema.String,
				},
				Desc: "销售代表, 多个销售代表用逗号分隔",
			},
			"start_date": {
				Type: schema.String,
				Desc: "开始日期，格式为YYYY-MM-dd，非必填",
			},
			"end_date": {
				Type: schema.String,
				Desc: "结束日期，格式为YYYY-MM-dd，非必填",
			},
		}),
	}
}

func QuerySales(ctx context.Context, param QuerySalesParams) (string, error) {
	// --- 默认值处理 ---
	city := param.City
	sortBy := param.SortBy
	order := param.Order
	startDate := param.StartDate
	endDate := param.EndDate
	salesRep := param.SalesRep

	if city == "" {
		city = "西安市"
	}
	if sortBy == "" {
		sortBy = "sale_total"
	}
	if order == "" {
		order = "DESC"
	}

	// 处理日期条件
	var dateCondition string
	var dateParams []interface{}

	if startDate == "" && endDate == "" {
		// 查询最近一个月的数据
		dateCondition = "AND sale_date >= DATE_SUB(NOW(), INTERVAL 1 MONTH)"
	} else {
		// 使用提供的日期范围
		if startDate != "" {
			dateCondition += "AND sale_date >= ? "
			dateParams = append(dateParams, startDate)
		}
		if endDate != "" {
			dateCondition += "AND sale_date <= ? "
			dateParams = append(dateParams, endDate)
		}
	}

	// 处理销售代表条件
	var repCondition string
	var repParams []interface{}

	if len(salesRep) > 0 {
		// 构建IN语句的占位符
		placeholders := ""
		for i, _ := range salesRep {
			if i > 0 {
				placeholders += ", "
			}
			placeholders += "?"
			repParams = append(repParams, salesRep[i])
		}
		repCondition = fmt.Sprintf("AND sales_rep IN (%s)", placeholders)
	}

	// 2. 连接数据库
	// 从环境变量获取数据库连接信息
	username := happyUtil.GetEnv("MYSQL_USERNAME")
	password := happyUtil.GetEnv("MYSQL_PASSWORD")
	host := happyUtil.GetEnv("MYSQL_HOST")
	port := happyUtil.GetEnv("MYSQL_PORT")
	database := happyUtil.GetEnv("MYSQL_DB")

	// 拼接DSN字符串
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		username, password, host, port, database)
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		log.Fatalf("Failed to open mysql: %v", err)
	}

	if err := db.Ping(); err != nil {
		log.Fatalf("Failed to connect to mysql: %v", err)
	}

	// 构建参数列表
	params := []interface{}{city}
	params = append(params, dateParams...)
	params = append(params, repParams...)

	// 构建完整的SQL查询
	querySQL := fmt.Sprintf(`
			SELECT store_name, location, sale_total, medicine, city, district, sales_rep
			FROM medicine_sale_summary
			WHERE city = ? AND location != '' AND location IS NOT NULL AND sale_total > 0 %s %s
			ORDER BY %s %s
		`, dateCondition, repCondition, sortBy, order)

	// 执行查询
	rows, err := db.QueryContext(ctx, querySQL, params...)
	if err != nil {
		return "", err
	}
	defer rows.Close()

	var records []SaleRecord
	for rows.Next() {
		var r SaleRecord
		if err := rows.Scan(&r.StoreName, &r.Location, &r.SaleTotal, &r.Medicine, &r.City, &r.District, &r.SalesRep); err != nil {
			continue
		}
		records = append(records, r)
	}

	toonBytes, err := toon.Marshal(records)
	if err != nil {
		return "", err
	}
	return string(toonBytes), nil
}

func NewQuerySalesTool() tool.InvokableTool {
	return utils.NewTool(QuerySalesToolInfo(), QuerySales)
}
