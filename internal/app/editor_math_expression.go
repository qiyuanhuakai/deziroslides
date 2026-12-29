package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

var formulaOps = map[token.Token]string{
	token.ADD: "add", token.SUB: "sub", token.MUL: "mul", token.QUO: "div", token.LSS: "lt", token.GTR: "gt", token.LEQ: "lte", token.GEQ: "gte", token.EQL: "eq", token.NEQ: "ne", token.LAND: "and", token.LOR: "or",
}
var formulaNames = strings.Fields("sinRad sinDeg cosRad cosDeg tanRad tanDeg sqrt abs log exp pow atan2Rad min max vec vx vy norm dot vadd vsub vscale choose")
var clockNames = strings.Fields("sceneMs stepMs localMs progress stepProgress")

// The parser only recognizes a small notation for the existing expression
// tree. No statements, imports, selectors, user functions or evaluation.
func parseMathField(text string) (any, error) {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > 8192 {
		return nil, errors.New("INVALID_EXPRESSION")
	}
	if strings.HasPrefix(text, "{") {
		var expr O
		if err := json.Unmarshal([]byte(text), &expr); err != nil {
			return nil, err
		}
		return expr, nil
	}
	root, err := parser.ParseExpr(text)
	if err != nil {
		return nil, err
	}
	left := 2048
	var emit func(ast.Expr, int) (any, error)
	emit = func(e ast.Expr, depth int) (any, error) {
		left--
		if depth > 48 || left < 0 {
			return nil, errors.New("EXPRESSION_LIMIT")
		}
		sub := func(e ast.Expr) (any, error) { return emit(e, depth+1) }
		switch v := e.(type) {
		case *ast.ParenExpr:
			return sub(v.X)
		case *ast.BasicLit:
			if v.Kind == token.FLOAT || v.Kind == token.INT {
				n, err := strconv.ParseFloat(v.Value, 64)
				if err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) {
					return n, nil
				}
			}
		case *ast.Ident:
			name := v.Name
			if name == "true" || name == "false" {
				return name == "true", nil
			}
			if name == "pi" || name == "π" {
				return math.Pi, nil
			}
			if name == "x" || name == "t" {
				return O{"input": name}, nil
			}
			if name == "memberIndex" {
				return O{"memberIndex": true}, nil
			}
			if slices.Contains(clockNames, name) {
				return O{"time": name}, nil
			}
			return O{"var": name}, nil
		case *ast.BinaryExpr:
			op := formulaOps[v.Op]
			if op == "" {
				break
			}
			a, err := sub(v.X)
			if err != nil {
				return nil, err
			}
			b, err := sub(v.Y)
			if err != nil {
				return nil, err
			}
			return O{"op": op, "args": []any{a, b}}, nil
		case *ast.UnaryExpr:
			arg, err := sub(v.X)
			if err != nil {
				return nil, err
			}
			switch v.Op {
			case token.ADD:
				return arg, nil
			case token.SUB:
				if n, ok := arg.(float64); ok {
					return -n, nil
				}
				return O{"op": "sub", "args": []any{0., arg}}, nil
			case token.NOT:
				return O{"op": "not", "args": []any{arg}}, nil
			}
		case *ast.CallExpr:
			id, ok := v.Fun.(*ast.Ident)
			if !ok || v.Ellipsis.IsValid() {
				break
			}
			op := id.Name
			if slices.Contains([]string{"parameter", "pointX", "pointY"}, op) && len(v.Args) == 1 {
				literal, ok := v.Args[0].(*ast.BasicLit)
				if !ok || literal.Kind != token.STRING {
					break
				}
				name, err := strconv.Unquote(literal.Value)
				if err != nil {
					return nil, err
				}
				if op == "parameter" {
					return O{"var": name}, nil
				}
				return O{"pointId": name, "coordinate": strings.ToLower(op[5:])}, nil
			}
			if !slices.Contains(formulaNames, op) {
				break
			}
			if op == "choose" {
				op = "if"
			}
			args := []any{}
			for _, a := range v.Args {
				value, err := sub(a)
				if err != nil {
					return nil, err
				}
				args = append(args, value)
			}
			return O{"op": op, "args": args}, nil
		}
		return nil, fmt.Errorf("INVALID_EXPRESSION @%d", e.Pos())
	}
	return emit(root, 0)
}

func mathExpression(v any) string {
	switch value := v.(type) {
	case float64:
		return strconv.FormatFloat(value, 'g', -1, 64)
	case bool:
		return strconv.FormatBool(value)
	case O:
		op := store.Str(value["op"])
		if op != "" {
			args := []string{}
			for _, arg := range store.List(value["args"]) {
				args = append(args, mathExpression(arg))
			}
			if len(args) == 2 {
				for key, name := range formulaOps {
					if op == name {
						return "(" + args[0] + " " + key.String() + " " + args[1] + ")"
					}
				}
			}
			if op == "if" {
				op = "choose"
			}
			if len(args) > 0 && slices.Contains(formulaNames, op) {
				return op + "(" + strings.Join(args, ", ") + ")"
			}
			return jsonText(value)
		}
		if key := store.Str(value["var"]); key != "" {
			if token.IsIdentifier(key) && !slices.Contains(clockNames, key) && !slices.Contains(strings.Fields("x t pi π memberIndex true false"), key) {
				return key
			}
			return "parameter(" + strconv.Quote(key) + ")"
		}
		if key := store.Str(value["input"]); key != "" {
			return key
		}
		if key := store.Str(value["time"]); key != "" {
			return key
		}
		if value["memberIndex"] == true {
			return "memberIndex"
		}
		if key := store.Str(value["pointId"]); key != "" {
			return "point" + strings.ToUpper(store.Str(value["coordinate"])) + "(" + strconv.Quote(key) + ")"
		}
	}
	return jsonText(v)
}
