package controllers

import (
	"exchangeapp/dto"
	"exchangeapp/services"
	"net/http"

	"github.com/gin-gonic/gin"
)

// ExchangeRateController 汇率接口。
type ExchangeRateController struct {
	rateService services.ExchangeRateService
}

func NewExchangeRateController(rateService services.ExchangeRateService) *ExchangeRateController {
	return &ExchangeRateController{rateService: rateService}
}

// Create 录入汇率
//
//	@Summary		手工录入汇率
//	@Description	定时任务已自动拉取汇率，此接口用于外部 API 不可用时补录。
//	@Description	rate 用字符串传递以避免 JSON 数字解析时的浮点精度丢失。
//	@Tags			汇率
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		dto.CreateExchangeRateRequest	true	"汇率信息"
//	@Success		201		{object}	dto.Response{data=dto.ExchangeRateResponse}
//	@Failure		400		{object}	dto.Response	"汇率格式非法 / 同币种"
//	@Failure		401		{object}	dto.Response	"未登录"
//	@Router			/exchange-rates [post]
func (c *ExchangeRateController) Create(ctx *gin.Context) {
	var req dto.CreateExchangeRateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		respondBindError(ctx, err)
		return
	}

	resp, err := c.rateService.Create(req)
	if err != nil {
		respondError(ctx, err)
		return
	}

	ctx.JSON(http.StatusCreated, dto.OK(resp))
}

// List 汇率列表
//
//	@Summary		汇率列表
//	@Description	按日期倒序。可按源币种/目标币种筛选。数据由定时任务每小时从
//	@Description	frankfurter.dev（欧洲央行）拉取。
//	@Tags			汇率
//	@Produce		json
//	@Param			page		query		int		false	"页码，默认 1"
//	@Param			page_size	query		int		false	"每页条数，默认 10，上限 100"
//	@Param			from		query		string	false	"源币种，如 USD"
//	@Param			to			query		string	false	"目标币种，如 CNY"
//	@Success		200			{object}	dto.Response{data=dto.ExchangeRateListResponse}
//	@Router			/exchange-rates [get]
func (c *ExchangeRateController) List(ctx *gin.Context) {
	var query dto.ExchangeRateListQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		respondBindError(ctx, err)
		return
	}

	resp, err := c.rateService.List(query)
	if err != nil {
		respondError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, dto.OK(resp))
}

// Convert 货币换算
//
//	@Summary		货币换算
//	@Description	使用 decimal 精确计算，结果保留 2 位小数（四舍五入）。
//	@Description	amount 用字符串传递以避免精度丢失。使用该币种对的最新汇率。
//	@Tags			汇率
//	@Produce		json
//	@Param			from	query		string	true	"源币种，如 USD"
//	@Param			to		query		string	true	"目标币种，如 CNY"
//	@Param			amount	query		string	true	"金额，如 100"
//	@Success		200		{object}	dto.Response{data=dto.ConvertResponse}
//	@Failure		400		{object}	dto.Response	"金额非法 / 同币种"
//	@Failure		404		{object}	dto.Response	"该币种对的汇率不存在"
//	@Router			/exchange-rates/convert [get]
func (c *ExchangeRateController) Convert(ctx *gin.Context) {
	var query dto.ConvertQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		respondBindError(ctx, err)
		return
	}

	resp, err := c.rateService.Convert(query)
	if err != nil {
		respondError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, dto.OK(resp))
}
