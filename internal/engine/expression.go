package engine

import "github.com/qiyuanhuakai/deziroslides/core/expr"

type Context = expr.Context

func tooLong(s string) bool                           { return expr.TooLong(s) }
func checked(v any) (any, error)                      { return expr.Checked(v) }
func ValueFor(def Object, v any) (any, error)         { return expr.ValueFor(def, v) }
func Initial(def Object) (any, error)                 { return expr.Initial(def) }
func Evaluate(v any, c Context) (any, error)          { return expr.Evaluate(v, c) }
func evaluateAt(v any, c Context, p any) (any, error) { return expr.EvaluateAt(v, c, p) }
func same(a, b any) bool                              { return expr.Same(a, b) }
func BindingKey(b Object) string                      { return expr.BindingKey(b) }
func bindingFallback(property string) any             { return expr.BindingFallback(property) }
func ResolveBindings(scene Object, ctx Context, issues *[]string) Object {
	return expr.ResolveBindings(scene, ctx, issues)
}
