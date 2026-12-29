package app

import "github.com/qiyuanhuakai/deziroslides/internal/store"

func parseMathField(text string) (any, error) { return store.ParseMathField(text) }
func mathExpression(value any) string         { return store.MathExpression(value) }
