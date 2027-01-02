package luahost

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	lua "github.com/yuchanns/moelua"
)

// Prune in place. Replacing the global string table alone leaves its
// original methods accessible through the string metatable.
func retain(s *lua.State, t *lua.Table, names string) error {
	if t == nil {
		return fault("execution_disabled", "missing base library")
	}
	allowed := strings.Fields(names)
	var remove []lua.Value
	err := t.ForEach(func(k, v lua.Value) error {
		name, ok := s.ToString(k)
		if !ok || !slices.Contains(allowed, name) {
			remove = append(remove, k)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, k := range remove {
		if err := t.Set(k, lua.Nil()); err != nil {
			return err
		}
	}
	return nil
}

func restrict(s *lua.State, seed *uint32) error {
	for _, lib := range []struct{ name, allow string }{
		{"string", "len sub lower upper reverse char byte"},
		{"utf8", "len offset char codes"},
		{"math", "abs acos asin atan ceil cos deg exp floor fmod log max min modf pi rad sin sqrt tan tointeger type"},
		{"table", "insert remove"},
	} {
		if err := retain(s, s.TableOf(s.GetGlobal(lib.name)), lib.allow); err != nil {
			return err
		}
	}
	if err := retain(s, s.Globals(), "assert error type ipairs pcall select tonumber math string table utf8 _VERSION"); err != nil {
		return err
	}
	// Primitive conversions must not depend on pointer identities.
	s.RegisterFunc1("tostring", func(st *lua.State, args []lua.Value) (lua.Value, error) {
		if len(args) != 1 {
			return lua.Nil(), fmt.Errorf("tostring: expected one value")
		}
		v := args[0]
		var str string
		switch {
		case v.IsString():
			return v, nil
		case v.IsNil():
			str = "nil"
		case v.IsBool():
			str = strconv.FormatBool(v.IsTrue())
		case v.IsInt():
			str = strconv.FormatInt(v.Int(), 10)
		case v.IsFloat() && !math.IsNaN(v.Float()) && !math.IsInf(v.Float(), 0):
			str = strconv.FormatFloat(v.Float(), 'g', -1, 64)
		default:
			return lua.Nil(), fmt.Errorf("tostring requires a scalar")
		}
		return st.TryString(str)
	})
	// Iteration over maps is explicit and stable. The counter is shared by
	// all calls within the module, including calls from the top level.
	keysLeft, bytesLeft := 65536, 4<<20
	s.RegisterFunc1("keys", func(st *lua.State, args []lua.Value) (lua.Value, error) {
		if len(args) != 1 || !args[0].IsTable() {
			return lua.Nil(), fmt.Errorf("keys requires a record")
		}
		var names []string
		if err := st.TableOf(args[0]).ForEach(func(k, v lua.Value) error {
			name, ok := st.ToString(k)
			if !ok {
				return fmt.Errorf("keys requires string keys")
			}
			keysLeft--
			bytesLeft -= len(name)
			if keysLeft < 0 || bytesLeft < 0 {
				return fmt.Errorf("budget_exceeded: keys")
			}
			names = append(names, name)
			return nil
		}); err != nil {
			return lua.Nil(), err
		}
		slices.Sort(names)
		t, err := st.TryNewTable(len(names), 0)
		if err != nil {
			return lua.Nil(), err
		}
		h := st.Pin(t.Value())
		defer h.Release()
		for i, n := range names {
			v, err := st.TryString(n)
			if err != nil {
				return lua.Nil(), err
			}
			if err = t.SetInt(int64(i+1), v); err != nil {
				return lua.Nil(), err
			}
		}
		return t.Value(), nil
	})
	if seed != nil {
		n := *seed
		s.RegisterFunc1("random", func(st *lua.State, args []lua.Value) (lua.Value, error) {
			if len(args) != 0 {
				return lua.Nil(), fmt.Errorf("random takes no arguments")
			}
			n = n*1664525 + 1013904223
			return lua.Float(float64(n) / 4294967296), nil
		})
	}
	return nil
}
