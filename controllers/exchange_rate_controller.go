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

// Create POST /api/exchange-rates（需登录）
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

// List GET /api/exchange-rates（公开）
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

// Convert GET /api/exchange-rates/convert（公开）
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
